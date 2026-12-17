# 班费账本（classfee）模块约定（给 AI 编码工具和自己看）

这是一个 Vibebooth 模块，遵循模块规范 `platform: 1`：https://github.com/Beane-Big/vibebooth/blob/main/docs/module-spec.md 。不符合规范时 `npm run pack` 会直接报错。

- 模块 id 是 `classfee`：页面在 `/apps/classfee/` 下，接口在 `/api/classfee/` 下，容器叫 `classfee-frontend` 和 `classfee-backend`。装到平台后不要再改 id。
- 不要自己写网关路由标签、端口映射或网络，安装器会补上；`compose.yaml` 允许的字段见规范。
- 图标只有一份：根目录的 `icon.svg`（`module.yaml` 里的 `icon`）。构建前端时由 `frontend/vite-icon.ts` 自动复制并渲染 `apple-touch-icon.png` 写进 `index.html`。不要在 `frontend/` 里另放图标；图标里不要用 `<text>`、`<image>`、`<style>`、`<script>`。
- 不写登录代码。后端使用 SDK `github.com/Beane-Big/vibebooth/packages/sdk-go/auth` 校验网关注入的令牌。
- 班级成员与权限收敛在应用内部（参考 `family-score`）：
  - 通过平台核心 `http://core:8080/api/platform/ext/v1/users/{id}/contacts?mutual=1` 读取当前用户的互为好友联系人，通过 `GET /api/platform/ext/v1/users?ids=...&viewer=<sub >` 批量解析姓名与头像。独立模式或平台不可用时自动降级。
  - **创建者（`owner`）**：编辑班级信息、解散班级、添加/移除班级成员、设置/取消管理员、记账/报销、配置分类标签与免登录公示链接。
  - **管理员（`admin`）**：记账/报销、配置分类标签与免登录公示链接、退出班级。
  - **班级成员（`member`）**：只读查看班费流水、小票凭证、统计与导出，可自行创建新班级或退出当前班级。
- 后端必须保留免鉴权的 `GET /api/classfee/health`，正常时返回 2xx。
- 前端与平台打交道统一经过 `frontend/src/platform.ts`，收到 `401` 时必须用当前窗口跳 `/login?next=...`，严禁调用 `location.reload()`。
- 公示分享页不需要登录，靠平台的 `public-share` 特权：网关对 `/apps/classfee/s/` 和 `/api/classfee/s/` 不做登录校验。
  - 后端只在 `backend/share.go` 里给精确路径挂免登录处理，访问由 192 位随机令牌、有效期、撤销状态和可选提取码（带试错限流与 HttpOnly HMAC Cookie）控制；不要用路径前缀判断跳过鉴权。
  - 前端分享页单独构建（`frontend/vite.share.config.ts`，入口 `frontend/s/index.html` 和 `src/share/`），页面、脚本和图标全部位于 `dist/s/` 下；分享页不引用管理页资源，不经过 `platform.ts`，401 仅表示未输提取码。
- 所有金额在数据库与接口中统一以「分」（整数 `cents`）存储与计算，明细支持数量 × 单价自动计算，杜绝浮点误差。
- 数据只存在卷 `data` 中：SQLite 数据库位于 `/data/classfee.db`，小票凭证图片位于 `/data/receipts/`。解散班级、删除学期/记录/附件统一采用假删除（标记 `deleted_at`），保留数据库记录及磁盘凭证以便后续找回。改表结构需兼容老数据。
- 离开平台独立调试：`npm run standalone`（后端设置 `STANDALONE=1`，严禁写入 `compose.yaml`）。
- Dockerfile 里的 `ARG GOPROXY`、`ARG NPM_REGISTRY` 和缓存挂载不要删，服务器构建靠它们换镜像源与复用依赖缓存。
- 页面文案约定：保持界面简洁克制，不擅自添加多余说明文字或示例引导文案。

## 和平台耦合的等级

当前等级：4（用平台联系人数据）+ `public-share` 特权
