import { hvigor } from '@ohos/hvigor';
import { execFileSync } from 'child_process';
import { resolve } from 'path';

export function registerD2Engine(root: string): void {
  const engine = resolve(root, 'engine');
  const inputs = [
    'build.py', 'engine.go', 'engine_core.go', 'go.mod', 'go.sum',
    'patches/d2.patch', 'patches/dagro.patch', 'patches/elk-go.patch',
  ].map(file => resolve(engine, file));
  const outputs = ['arm64-v8a', 'x86_64'].map(abi =>
    resolve(root, 'd2', 'libs', abi, 'libd2_native_engine.so'));

  hvigor.nodesEvaluated(() => {
    const library = hvigor.getRootNode().getSubNodeByName('d2');
    if (!library) throw new Error('The d2 HAR module is missing.');

    const archive = resolve(root, process.env.D2_NATIVE_GO_ARCHIVE || '.build-cache/toolchain/go1.27.3.windows-amd64.zip');
    const ndk = process.env.D2_NATIVE_NDK || (process.env.DEVECO_HOME &&
      resolve(process.env.DEVECO_HOME, 'sdk/default/openharmony/native'));
    const proxy = process.env.D2_NATIVE_GO_PROXY;
    const options = [resolve(engine, 'build.py'), '--go-archive', archive];
    if (ndk) options.push('--ndk', resolve(root, ndk));
    if (proxy) options.push('--proxy-dir', resolve(root, proxy));

    library.registerTask({
      name: 'default@BuildD2Engine',
      postDependencies: ['default@PreBuild'],
      input(input) {
        input.files([...inputs, archive]);
        if (ndk) input.file(resolve(root, ndk, 'oh-uni-package.json'));
        input.property('sdkPath', ndk || '');
        input.property('goProxyDirectory', proxy || '');
      },
      output(output) {
        output.files(outputs);
      },
      run() {
        execFileSync('python', options, { cwd: root, stdio: 'inherit' });
      },
    });
  });
}
