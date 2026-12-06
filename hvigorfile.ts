import { appTasks } from '@ohos/hvigor-ohos-plugin';
import { registerD2Engine } from './hvigor/d2-engine';

registerD2Engine(__dirname);

export default {
  system: appTasks,
  plugins: [],
};
