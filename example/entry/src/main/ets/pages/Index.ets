/*
 * Copyright (c) 2026 Huawei Device Co., Ltd.
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 * Modified by d2-native contributors to demonstrate native D2 rendering.
 */

import { cancelNativeD2, renderNativeD2 } from '@wenfolio/d2-native';
import { hilog } from '@kit.PerformanceAnalysisKit';
import { image } from '@kit.ImageKit';
import { util } from '@kit.ArkTS';

const LOG_DOMAIN = 0x0d20;
const LOG_TAG = 'D2HarProbe';
const GRAPH = 'OfflineA -> OfflineB';

function graphForLayout(layout: string): string {
  return `vars: { d2-config: { layout-engine: ${layout} } }\n${GRAPH}`;
}

function slowTalaGraph(): string {
  let source = 'vars: { d2-config: { layout-engine: tala } }\n';
  for (let node = 0; node < 58; node++) {
    source += `n${node} -> n${(node + 17) % 59}\n`;
  }
  return source;
}

async function expectRejected(render: Promise<string>, expectedMessage: string): Promise<void> {
  try {
    await render;
  } catch (error) {
    if ((error as Error).message !== expectedMessage) {
      throw error as Error;
    }
    return;
  }
  throw new Error(`预期失败：${expectedMessage}，实际返回了 SVG`);
}

function confirmSvg(svg: string): void {
  if (!svg.startsWith('<svg') || !svg.includes('</svg>') ||
    !svg.includes('OfflineA') || !svg.includes('OfflineB')) {
    throw new Error('HAR 返回的 SVG 缺少预期节点');
  }
}

@Entry
@Component
struct Index {
  @State message: string = '准备验证离线渲染';
  @State preview: image.PixelMap | undefined = undefined;
  @State running: boolean = false;

  aboutToAppear(): void {
    hilog.warn(LOG_DOMAIN, LOG_TAG, 'READY');
    setTimeout((): void => {
      this.verify();
    }, 500);
  }

  private async showSvg(svg: string): Promise<void> {
    // ImageSource requires explicit dimensions on the outer SVG.
    const rootEnd = svg.indexOf('>');
    const root = svg.slice(0, rootEnd);
    const dimensions = / viewBox="0 0 ([1-9]\d*) ([1-9]\d*)"/.exec(root);
    if (dimensions === null) {
      throw new Error('SVG 缺少可预览的画布尺寸');
    }
    const previewRoot = root.replace(/ (?:width|height)="[^"]*"/g, '');
    const previewSvg = `${previewRoot} width="${dimensions[1]}" height="${dimensions[2]}"${svg.slice(rootEnd)}`;
    const bytes = new util.TextEncoder().encodeInto(previewSvg);
    const source = image.createImageSource(bytes.buffer.slice(0));
    try {
      const nextPreview = await source.createPixelMap();
      const previousPreview = this.preview;
      this.preview = nextPreview;
      if (previousPreview !== undefined) {
        await previousPreview.release();
      }
    } finally {
      await source.release();
    }
  }

  private async verify(): Promise<void> {
    if (this.running) {
      return;
    }
    this.running = true;
    this.message = '正在验证';
    let stage = 'render';
    try {
      let sampleSvg = '';
      for (const layout of ['dagre', 'elk', 'tala']) {
        stage = `render-${layout}`;
        const svg = await renderNativeD2(layout, graphForLayout(layout), false, (): void => {});
        stage = `validate-${layout}`;
        confirmSvg(svg);
        hilog.warn(LOG_DOMAIN, LOG_TAG, 'SVG_OK %{public}s', layout);
        if (layout === 'dagre') {
          sampleSvg = svg;
        }
      }
      stage = 'invalid-input';
      await expectRejected(renderNativeD2('invalid', 'a: {', false, (): void => {}), 'd2-render-failed');
      hilog.warn(LOG_DOMAIN, LOG_TAG, 'INVALID_INPUT_OK');

      stage = 'queued-cancel';
      const preceding = renderNativeD2('preceding', GRAPH, false, (): void => {});
      let queuedStarted = false;
      const queued = expectRejected(renderNativeD2('queued', GRAPH, false, (): void => {
        queuedStarted = true;
      }), 'd2-cancelled');
      cancelNativeD2('queued');
      await queued;
      confirmSvg(await preceding);
      if (queuedStarted) {
        throw new Error('已取消的排队任务触发了开始回调');
      }
      hilog.warn(LOG_DOMAIN, LOG_TAG, 'QUEUED_CANCEL_OK');

      stage = 'active-cancel';
      let activeStarted = false;
      const active = renderNativeD2('active', slowTalaGraph(), false, (): void => {
        activeStarted = true;
        cancelNativeD2('active');
      });
      await expectRejected(active, 'd2-cancelled');
      if (!activeStarted) {
        throw new Error('运行中取消用例没有收到开始回调');
      }
      hilog.warn(LOG_DOMAIN, LOG_TAG, 'ACTIVE_CANCEL_OK');

      stage = 'recovery';
      confirmSvg(await renderNativeD2('recovery', GRAPH, false, (): void => {}));
      stage = 'preview';
      await this.showSvg(sampleSvg);
      this.message = '通过：离线出图、取消和恢复';
      hilog.warn(LOG_DOMAIN, LOG_TAG, 'PASS');
    } catch (error) {
      const reason = `${stage} ${String(error)} ${JSON.stringify(error)}`;
      this.message = `失败：${reason}`;
      hilog.error(LOG_DOMAIN, LOG_TAG, 'FAIL %{public}s', reason);
    } finally {
      this.running = false;
    }
  }

  build() {
    Column({ space: 16 }) {
      Text(this.message)
        .id('d2-har-probe-result')
        .fontSize(24)
      if (this.preview !== undefined) {
        Image(this.preview)
          .objectFit(ImageFit.Contain)
          .height(220)
          .width('100%')
      }
      Button('重新验证')
        .enabled(!this.running)
        .onClick((): void => {
          this.verify();
        })
    }
    .justifyContent(FlexAlign.Center)
    .padding(24)
    .height('100%')
    .width('100%')
  }
}
