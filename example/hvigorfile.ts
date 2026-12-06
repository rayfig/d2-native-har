import { appTasks } from '@ohos/hvigor-ohos-plugin';
import { resolve } from 'path';
import { registerD2Engine } from '../hvigor/d2-engine';

registerD2Engine(resolve(__dirname, '..'));

export default {
  system: appTasks /* Built-in plugin of Hvigor. It cannot be modified. */,
  plugins: [] /* Custom plugin to extend the functionality of Hvigor. */,
};
