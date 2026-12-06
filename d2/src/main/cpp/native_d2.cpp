#include "napi/native_api.h"
#include <hilog/log.h>
#include <dlfcn.h>

#include <algorithm>
#include <atomic>
#include <condition_variable>
#include <cstdint>
#include <deque>
#include <memory>
#include <mutex>
#include <string>
#include <unordered_map>
#include <unordered_set>

namespace {
constexpr size_t kMaxSource = 2048;
constexpr int kMaxSvg = 512 * 1024;
constexpr int kCancelled = 6;
constexpr int kTimeout = 7;
using RenderFn = int (*)(uint64_t, const char *, int, int, const uint32_t *, char **, int *);
using FreeFn = void (*)(void *);
std::once_flag loadOnce;
RenderFn engineRender = nullptr;
FreeFn engineFree = nullptr;
std::atomic<uint64_t> sequence{0};

void LoadEngine()
{
    void *library = dlopen("libd2_native_engine.so", RTLD_NOW | RTLD_LOCAL);
    if (library) {
        engineRender = reinterpret_cast<RenderFn>(dlsym(library, "WfD2RenderCancelable"));
        engineFree = reinterpret_cast<FreeFn>(dlsym(library, "WfD2Free"));
    }
    OH_LOG_Print(LOG_APP, LOG_WARN, 0x02f0, "WfNativeD2", "%{public}s",
                 engineRender && engineFree ? "engine-loaded" : "engine-load-failed");
}

struct Job {
    napi_env env;
    napi_deferred deferred{};
    napi_async_work work{};
    napi_threadsafe_function started{};
    std::string id;
    std::string source;
    uint64_t number = ++sequence;
    alignas(4) uint32_t stop = 0; // Accessed atomically by the owner and by Go through the C ABI.
    bool scheduled = false; // Protected by lock.
    bool dark = false;
    char *svg = nullptr;
    int length = 0;
    int status = -1;
};

void Mark(const Job *job, const char *event)
{
    OH_LOG_Print(LOG_APP, LOG_WARN, 0x02f0, "WfNativeD2", "%{public}s job=%{public}llu",
                 event, static_cast<unsigned long long>(job->number));
}

std::mutex lock;
std::condition_variable turn;
using Queue = std::deque<Job *>;
std::unordered_map<napi_env, Queue> owners;
std::unordered_set<napi_env> cleanupEnvironments;
Queue ready; // Only the head of each owner's FIFO may occupy an N-API worker.
Job *running = nullptr;

void Remove(Queue &q, Job *job)
{
    auto pos = std::find(q.begin(), q.end(), job);
    if (pos != q.end()) q.erase(pos);
}

bool Stopped(const Job *job)
{
    return __atomic_load_n(&job->stop, __ATOMIC_ACQUIRE) != 0;
}

void Stop(Job *job)
{
    if (!__atomic_exchange_n(&job->stop, 1u, __ATOMIC_ACQ_REL)) Mark(job, "cancel-request");
}

void Execute(napi_env, void *data)
{
    auto *job = static_cast<Job *>(data);
    {
        std::unique_lock<std::mutex> guard(lock);
        turn.wait(guard, [&] { return Stopped(job) || (!running && !ready.empty() && ready.front() == job); });
        Remove(ready, job);
        if (Stopped(job)) {
            job->status = kCancelled;
            turn.notify_all();
            return;
        }
        running = job;
    }
    std::call_once(loadOnce, LoadEngine);
    if (Stopped(job)) {
        job->status = kCancelled;
    } else if (engineRender && engineFree) {
        // Runtime owns the callback. Never pass Job* to a callback that may run after this work settles.
        const napi_status notified = napi_call_threadsafe_function(job->started, nullptr, napi_tsfn_nonblocking);
        if (notified == napi_ok) {
            Mark(job, "render-start");
            job->status = engineRender(job->number, job->source.data(), static_cast<int>(job->source.size()),
                                       job->dark ? 1 : 0, &job->stop, &job->svg, &job->length);
            Mark(job, job->status == kCancelled ? "compute-cancelled" : job->status == kTimeout ? "compute-timeout" :
                      job->status == 0 ? "render-ok" : "render-failed");
        } else if (notified == napi_closing) {
            job->started = nullptr;
        }
    }
    {
        std::lock_guard<std::mutex> guard(lock);
        running = nullptr;
    }
    turn.notify_all();
}

void SettleAndDelete(Job *job, bool settle, bool envAvailable = true)
{
    if (settle) {
        napi_value result = nullptr;
        bool ok = !Stopped(job) && job->status == 0 && job->svg && job->length > 0 && job->length <= kMaxSvg;
        if (ok && napi_create_string_utf8(job->env, job->svg, job->length, &result) == napi_ok) {
            napi_resolve_deferred(job->env, job->deferred, result);
        } else {
            const char *reason = Stopped(job) || job->status == kCancelled ? "d2-cancelled" :
                                 job->status == kTimeout ? "d2-timeout" : "d2-render-failed";
            napi_value error = nullptr;
            if (napi_create_string_utf8(job->env, reason, NAPI_AUTO_LENGTH, &result) == napi_ok &&
                napi_create_error(job->env, nullptr, result, &error) == napi_ok)
                napi_reject_deferred(job->env, job->deferred, error);
        }
    }
    if (job->svg) engineFree(job->svg);
    if (job->started) napi_release_threadsafe_function(job->started, napi_tsfn_release);
    if (envAvailable) napi_delete_async_work(job->env, job->work);
    delete job;
}

// All N-API scheduling/settlement for a particular Env stays on its own JS thread.
void ScheduleHead(napi_env env)
{
    while (true) {
        Job *job;
        {
            std::lock_guard<std::mutex> guard(lock);
            auto it = owners.find(env);
            if (it == owners.end() || it->second.empty()) return;
            job = it->second.front();
            // Promise settlement may submit and schedule the next job before Complete returns.
            if (job->scheduled) return;
            job->scheduled = true;
            ready.push_back(job);
        }
        if (napi_queue_async_work(env, job->work) == napi_ok) return;
        {
            std::lock_guard<std::mutex> guard(lock);
            Remove(ready, job);
            auto &q = owners.at(env);
            q.pop_front();
            if (q.empty()) owners.erase(env);
        }
        turn.notify_all();
        SettleAndDelete(job, true);
    }
}

void Complete(napi_env env, napi_status status, void *data)
{
    auto *job = static_cast<Job *>(data);
    bool alive;
    {
        std::lock_guard<std::mutex> guard(lock);
        Remove(ready, job);
        auto it = owners.find(job->env);
        alive = it != owners.end();
        if (alive) {
            Remove(it->second, job);
            if (it->second.empty()) owners.erase(it);
        }
    }
    turn.notify_all();
    if (status != napi_ok) job->status = -1;
    SettleAndDelete(job, alive && env != nullptr, env != nullptr);
    if (alive && env) ScheduleHead(env);
}

bool Text(napi_env env, napi_value value, size_t limit, std::string &out)
{
    size_t length = 0, copied = 0;
    if (napi_get_value_string_utf8(env, value, nullptr, 0, &length) != napi_ok || !length || length > limit)
        return false;
    out.resize(length + 1);
    if (napi_get_value_string_utf8(env, value, out.data(), out.size(), &copied) != napi_ok || copied != length)
        return false;
    out.resize(copied);
    return true;
}

napi_value Fail(napi_env env, const char *message)
{
    napi_throw_error(env, nullptr, message);
    return nullptr;
}
} // namespace

void CloseNativeD2Env(void *data)
{
    const std::unique_ptr<napi_env> hook(static_cast<napi_env *>(data));
    const napi_env env = *hook;
    Queue jobs;
    {
        std::lock_guard<std::mutex> guard(lock);
        cleanupEnvironments.erase(env);
        auto it = owners.find(env);
        if (it == owners.end()) return;
        jobs.swap(it->second);
        owners.erase(it);
        for (auto *job : jobs) Stop(job);
        // A scheduled head is released by its completion callback.
        if (!jobs.empty() && jobs.front()->scheduled) jobs.pop_front();
    }
    turn.notify_all();
    for (auto *job : jobs) SettleAndDelete(job, false);
}

napi_status EnsureNativeD2EnvCleanup(napi_env env)
{
    std::lock_guard<std::mutex> guard(lock);
    if (!cleanupEnvironments.insert(env).second) return napi_ok;
    // OpenHarmony keys cleanup hooks by data, which must be unique within an environment.
    auto hook = std::make_unique<napi_env>(env);
    const napi_status status = napi_add_env_cleanup_hook(env, CloseNativeD2Env, hook.get());
    if (status == napi_ok) hook.release();
    else cleanupEnvironments.erase(env);
    return status;
}

napi_value RenderNativeD2(napi_env env, napi_callback_info info)
{
    size_t argc = 4;
    napi_value args[4] = {};
    napi_valuetype callbackType = napi_undefined;
    auto job = std::make_unique<Job>();
    job->env = env;
    if (napi_get_cb_info(env, info, &argc, args, nullptr, nullptr) != napi_ok || argc != 4 ||
        !Text(env, args[0], 100, job->id) || !Text(env, args[1], kMaxSource, job->source) ||
        napi_get_value_bool(env, args[2], &job->dark) != napi_ok ||
        napi_typeof(env, args[3], &callbackType) != napi_ok || callbackType != napi_function) return Fail(env, "d2-input");
    {
        std::lock_guard<std::mutex> guard(lock);
        auto it = owners.find(env);
        if (it != owners.end() && std::any_of(it->second.begin(), it->second.end(), [&](Job *j){return j->id == job->id;}))
            return Fail(env, "d2-duplicate");
    }
    napi_value name = nullptr, promise = nullptr;
    if (napi_create_string_utf8(env, "NativeD2", NAPI_AUTO_LENGTH, &name) != napi_ok ||
        napi_create_promise(env, &job->deferred, &promise) != napi_ok ||
        napi_create_async_work(env, nullptr, name, Execute, Complete, job.get(), &job->work) != napi_ok)
        return Fail(env, "d2-unavailable");
    if (napi_create_threadsafe_function(env, args[3], nullptr, name, 1, 1, nullptr, nullptr,
                                        nullptr, nullptr, &job->started) != napi_ok) {
        napi_delete_async_work(env, job->work);
        return Fail(env, "d2-unavailable");
    }
    napi_unref_threadsafe_function(env, job->started);
    bool first;
    {
        std::lock_guard<std::mutex> guard(lock);
        auto &q = owners[env];
        first = q.empty();
        Mark(job.get(), "queued");
        q.push_back(job.release());
    }
    if (first) ScheduleHead(env);
    return promise;
}

napi_value CancelNativeD2(napi_env env, napi_callback_info info)
{
    size_t argc = 1;
    napi_value arg = nullptr, result = nullptr;
    std::string id;
    if (napi_get_cb_info(env, info, &argc, &arg, nullptr, nullptr) != napi_ok || argc != 1 || !Text(env, arg, 100, id))
        return Fail(env, "d2-input");
    Job *unscheduled = nullptr;
    {
        std::lock_guard<std::mutex> guard(lock);
        auto it = owners.find(env);
        if (it != owners.end()) {
            auto &q = it->second;
            auto pos = std::find_if(q.begin(), q.end(), [&](Job *job){return job->id == id;});
            if (pos != q.end()) {
                Stop(*pos);
                if (!(*pos)->scheduled) {
                    unscheduled = *pos;
                    q.erase(pos);
                    if (q.empty()) owners.erase(it);
                }
            }
        }
    }
    turn.notify_all();
    if (unscheduled) {
        Mark(unscheduled, "queue-cancelled");
        SettleAndDelete(unscheduled, true);
    }
    napi_get_undefined(env, &result);
    return result;
}
