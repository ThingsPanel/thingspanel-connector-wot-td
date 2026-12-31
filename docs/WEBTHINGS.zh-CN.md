# WoT TD / WebThings Gateway 2.0 接入说明（候选评审）

## 适用范围
此连接器根据 W3C WoT Thing Description 1.1 读取单个 Thing 的标量属性。每个可读属性映射为独立逻辑设备，遥测字段为 value、property、unit、observed_at。支持即时 GET 以及有界 SSE 观察回退；不支持设备写入、自动扫描、全量迁移、历史回填或 1.x legacy links。显式 TD 必须含稳定 id。

## 配置
1. 在 WebThings Gateway 2.0 中确认目标 Thing 的 TD URL（例如 `https://gateway.example.local/things/example`，示例并非真实地址）。按网关自身的授权流程获得对该 Thing 的合法访问令牌，尽量限定只读范围。真实生产 OAuth 签发、交换与续期尚未验收；本评审不宣称该流程已自动化。
2. 安装前由维护方核对正式签名目录、容器/架构与网络隔离。仅允许经批准的目标地址，运维的 DEVICE_ALLOWED_CIDRS 设置为目标确切 /32 或 /128，不开放无限网段或跨租户访问；HTTPS 必须信任正确的设备证书，不能关闭验证。测试 CA 不能带进生产。
3. 接入点表单填 base_url（完整 TD URL）和可选 api_key（Bearer；有令牌必须 HTTPS）。不要将令牌放进 URL、截图或日志；使用单独的适当授权。
4. 发现属性，选择并绑定到 ThingsPanel；配置遥测 value、property、unit、observed_at，校验当前值及历史。若选择显式在线状态模型，独立设备配置 heartbeat=0 和 online_timeout=0；不要覆盖他人的共用配置。
5. 查看当前值和历史曲线。原 TD URL、id 与属性名称必须保持稳定以延续设备身份。撤销令牌应显示离线且停止新增数据；上次读数仅为历史，不代表当前有效。重授权后按原绑定恢复采集；不应重新创建重复设备。

## 验收依据与待办
- [真实 Gateway 2.0.0 CI](https://github.com/ThingsPanel/thingspanel-connector-wot-td/actions/runs/52751932869)：锁定 d53b87cf4b8cf968b3829761db6dbe6ee3f4540d 源码、本地可信实验 TLS、虚拟 Thing、实际所有者测试会话，读值 20→37、身份不变、撤销明确 HTTP 401。
- [实际 CE v1.4.9 原生 MQTT + PostgreSQL CI](https://github.com/ThingsPanel/thingspanel-connector-wot-td/actions/runs/52754214928)：独立合成可信 TD、实际 SDK 发现及绑定，当前值 20→37→离线保留旧37且无新历史→恢复42，历史 1/2/2/3。平台流程是隔离验证，不是生产部署。
- 正式 All-in-One v1.4.10 的默认后端镜像是 v1.4.9。仍需正式签名安装、租户网络隔离、真实部署证书/用户授权及硬件现场验收。当前文档为评审资料，不是可安装发布包。

参考：[W3C TD 1.1](https://www.w3.org/TR/wot-thing-description11/) · [WebThings Gateway 开发说明](https://webthings.io/docs/gateway/hacking/).

## 2027-01-01 Agent 安装复核
[真实双架构隔离验收](https://github.com/ThingsPanel/thingspanel-connector-wot-td/actions/runs/53027080105) AMD64 / ARM64 均成功。使用实际 v121 Agent 及候选本地归档的真实哈希和大小，但签名为临时实验根。实验容器为非 root、只读、无挂载；局域网**无令牌**合成 HTTP 端点即时读出 0 / false，有界 SSE 回退 17.25，静默 SSE 不造样本，跨域跳转不接受；未授权地址、明文 Bearer、未信任的自签 TLS 均拒绝，未向服务器发送令牌；恢复相同身份，撤销后容器停止。仍需客户现场有效 TLS 和授权；不能靠关闭证书校验、临时实验信任或未声明安装参数解决。旧 Gateway 2.0 的可信 HTTPS 软件互操作已经另行验证，此次不代表现场实机或正式上架。
