# HopAxis 支付、余额充值与套餐直付

管理员在「客户与计费 → 支付渠道」选择收款渠道及单笔限额。登录用户从用户中心 `/portal` 的充值入口访问面板同源路径 `/pay`，按人民币金额创建待支付订单。支付完成后刷新订单，可从余额购买套餐。开通直付后也可从套餐页选择「套餐在线直付」，核对金额再付款。所有通道默认关闭。余额只记人民币，USDT 报价和收款由商户的 GMPay 网关处理。面板未提供退款、拒付冲正、外币兑换或钱包托管。

## 面板配置和授权

1. 使用主管理员浏览器会话打开「支付渠道 → 配置商户」。为每个渠道分别填写公开 HTTPS 源站和完整商户凭据。密钥只写入，显示时仅保留商户号末四位。切换输入渠道将清空未提交字段。请在可信设备上操作。自有网关地址限公网域名 HTTPS 443，不接受本地地址、私有解析结果、重定向和代理。
2. 点击「保存并停用该渠道」。保存立即生效，原来同名的文件配置被覆盖，本渠道的新单和站内授权同时关闭，其他渠道不变。面板凭据用控制器本机身份派生分渠道密钥，经 AES-GCM 加密后写入 KV。数据库备份含密文，恢复时需要原本机身份。持有主机身份和数据库的人员可恢复凭据，须分别保护。解密失败时停用故障渠道，不会自动切回文件。
3. 核对回调地址、商户尾号和模式，点「只读自检」。Stripe 核对账户，PayPal 检查应用令牌，支付宝、微信和易支付发送随机订单号的只读查单请求并验证平台签名。GMPay 直接模式读取同源 `/api/v1/version` 或 `/` 响应中的 `version`、`data.version`、`X-GMPay-Version` 或 `X-Epusdt-Version`。版本不可识别时会报告失败。版本号不证明支持签名回调，仍须核实网关配置。自检不会发起支付、捕获、发放或自动开启渠道。
4. 在「配置渠道」逐项启用，核对单笔范围、场景、手续费、查单和可选站内收银。只有需要时才启用套餐直付。测试模式不入账、不发放。停用渠道后已签名的旧单仍可核对。替换或移除面板配置会检查本渠道正式订单，有待付、创建中或七日内已取消、过期、失败的订单时先保留原凭据。移除后可以重新授权同名文件配置。
5. 管理 API 使用 `POST /api/v2/payments/merchants/{kind}`，传入 `revision`、`confirm: true`、`origin` 和下表中的单个 `channel` 对象。移除时改传 `revision`、`confirm: true`、`remove: true`。对同一路径加 `/test` 并提交 `revision` 可自检。保存前从 `GET /api/v2/payments` 刷新版本，含面板凭据时授权也须提交当前版本。客户、员工和 API 令牌不能管理商户。

## 订单规则和时限

「配置渠道」中的余额充值和直付商品名为独立的固定文本，留空沿用默认名称。上限 96 字节，不能有控制字符及 `& = < >`。名称传给支持商品描述的支付接口。每户待付款上限统计正在创建和待付款的充值及直付订单，1–100 笔，0 表示不限制笔数。同一请求号的重试不占新名额。支付宝、微信按钮可分别指定匹配的官方渠道或易支付方式，未指定时分别列出。选择后服务端也会禁止绕过路由创建新单。停用原渠道时请同时调整按钮路由。

- 充值等待时间可设 1–10080 分钟，默认 30。发布或编辑套餐时，可独立填写「在线直付等待时间（分钟）」并在结算确认页核对。留空和旧套餐沿用 30 分钟，1–10080 设置本地时限，**明确填 0 表示永不自动关闭待付款订单**。规则只影响后续新单。长期未付将占用库存、端口和优惠，请定期核对并取消或归档。长时间卡在创建中的异常单仍会回收。
- 本地关单时间 `close_at` 与收银入口有效期 `expires` 分开保存。网关链接、二维码和精确报价可能提前失效。零时限也不能延长商户报价，支付宝及微信在此模式下请求 30 分钟的商户入口。微信 H5 与易支付签名跳转入口最多展示 5 分钟。入口关闭后不再展示二维码、链接和 PayPal 扣款按钮。请先核实原订单，再决定是否取消。取消、过期或归档只释放本地预占，不能撤销已经发出的网关请求。
- 对支持主动核验的订单，用户可在 `/pay` 选择「向商户查单」，只查询本账户订单。管理员也可在「支付单记录」查单，或在收款规则打开自动恢复。支持支付宝、微信、易支付 v2、Stripe、PayPal 及受信桥接的 GMPay。查单限下单后七日内、每单间隔至少 30 秒，不会请求新扣款。只有验签或认证商户查询核实原订单、金额、币种、收款人及交易标识才结算。
- 迟到实收继续对账。过期或取消后的直付重新核对库存、优惠和授权，即使通知先于清理任务到达也执行相同检查。超出七日自动恢复期、商品已变更或无法发放时保留收款，由管理员核对补发。用户可用订单号追踪实收及权益状态。仅有同步返回链接、截图或手工填写的交易号不能入账。
- 管理 API `POST /api/v2/payments/settings` 支持 `rules` 对象，包含 `recharge_product`、`plan_product`、`pending_limit`、`recharge_minutes`。用 `routes` 对象将 `alipay` 或 `wechat` 映射到已启用的渠道键，空对象恢复分别展示。套餐字段为 `payment_minutes`。旧客户端不提交支付规则时保留现有值。

## 也可沿用主机文件配置

1. 在支付机构申请对应产品，自行确认商户能否收取 CNY。准备公网可达的 HTTPS 域名和受信任证书，保证网关能原样提交回调。代理不得改写请求正文、查询参数或验签头。控制器还承载双向 TLS 节点通信，反向代理部署需保留 Node 直连或 TLS 透传。
2. 将商户配置写入控制器本机的私有 JSON 文件，单独加密备份。敏感值不放命令行、前端、代码仓库和普通配置导出。控制器数据库备份不含这个文件，但包含账户、账务和待支付链接。
3. 设置环境变量 `HOPAXIS_PAYMENT_FILE` 为控制器进程可读的文件路径，重启控制器。解析错误时文件中的通道停止接单。只配置需要的通道，不要复制下方占位凭据到生产。
4. 在「支付渠道」核对模式和异步通知地址，选择「配置渠道」，保存单笔下限、上限和启用渠道。默认每笔 1 至 1,000 元。文件存在也不会自动开通。更换商户、应用、公开地址、模式等需要再次启用。私钥轮换时先处理完旧订单。
5. 管理员和用户会话独立，管理员登录不能代替用户创建付款订单。先用独立测试环境验证配置。带「测试」标识的订单只记录渠道确认结果，不会增加余额。正式渠道会产生真实的资金交易。

配置示例只展示 Stripe 测试模式。`origin` 必须是完整的 HTTPS 源站，可以包含端口，不带路径、查询参数和结尾斜杠。

```json
{
  "origin": "https://panel.example.org:9800",
  "channels": {
    "stripe": {
      "merchant": "acct_EXAMPLE",
      "secret": "sk_test_REPLACE_ME",
      "webhook": "whsec_REPLACE_ME",
      "live": false
    }
  }
}
```

systemd 部署时可以为 `hopaxis-controller` 配置服务覆盖项，通过 `LoadCredential` 将密钥文件提供给低权限控制器。Docker 部署时请将私有文件只读挂载到控制器，确保容器 UID 能读取该文件，避免挂载到 Node。

```ini
[Service]
LoadCredential=payment.json:/etc/hopaxis/payment.json
Environment=HOPAXIS_PAYMENT_FILE=%d/payment.json
```

```yaml
services:
  controller:
    environment:
      HOPAXIS_PAYMENT_FILE: /run/secrets/payment.json
    volumes:
      - /secure/hopaxis/payment.json:/run/secrets/payment.json:ro
```

## 各支付通道

键名填写在 `channels` 下。每项都要填写 `merchant` 和 `live`。`private_pem` 指本地商户 RSA 私钥的 PEM 内容，支持未加密的 PKCS#1 或 PKCS#8。`public_pem` 指支付平台的 RSA 验签公钥 PEM 内容，使用 PKIX 格式。两者须为不同的密钥，至少 2048 位。请用本地 JSON 序列化工具写入 PEM 字符串，换行由 JSON 的 `\n` 表示。

| 通道 | 其余配置及商户身份 | 通知与结算 |
| --- | --- | --- |
| `stripe` | `merchant` 为 `acct_` 开头的商户 ID。`secret` 填匹配模式的服务端密钥。`webhook` 填该端点的签名密钥。支持 `live: false` | [Stripe Checkout](https://docs.stripe.com/api/checkout/sessions/create) 使用托管收银台，开通 `checkout.session.completed` 和 `checkout.session.async_payment_succeeded` 两类完整事件。通过[回调验签](https://docs.stripe.com/webhooks/signature)后向商户账户重新查询会话，检查已付款、金额、币种及 PaymentIntent。暂不支持 Connect 或自定义收银台域名 |
| `alipay` | `merchant` 为卖家 PID，`app` 为 APPID，另填 `private_pem` 和 `public_pem`。使用公钥模式，支持 `live: false` | 支持手机网站、当面付扫码和[电脑网站支付](https://developer.alibaba.com/docs/doc.htm?articleId=105901&docType=1&treeId=237)，RSA2 签名跳转与异步通知，核对应用、卖家、商户订单号、渠道交易号、金额与终态 |
| `wechat` | `merchant` 为直连商户号，`app` 为关联 AppID，`merchant_serial` 为商户证书序列号，另填 `platform_key_id`、`private_pem`、`public_pem` 与 32 字节 API v3 密钥 `secret`。仅 `live: true` | [微信 Native](https://pay.wechatpay.cn/doc/v3/merchant/4012791877) 由控制器本地生成二维码，核对[微信支付公钥签名](https://pay.wechatpay.cn/doc/v3/merchant/4013053249)，解密成功交易通知并核对订单 |
| `paypal` | `merchant` 为收款商户 ID，`app` 为 Client ID，`secret` 为 Client Secret，`webhook` 为 Webhook ID。支持 `live: false` | [Orders v2](https://developer.paypal.com/api/orders/v2/) 收银台授权后回到充值页，用户明确点击确认扣款才申请捕获。订阅 `PAYMENT.CAPTURE.COMPLETED`，使用 [PayPal 回调核验](https://developer.paypal.com/api/rest/webhooks/rest/)并重查实际订单。收款前请核对[账户支持的币种](https://developer.paypal.com/api/codes/currency) |
| `epay` | `merchant` 为 PID，`endpoint` 为信任的 HTTPS 网关源站，`method` 选 `alipay` 或 `wxpay`，另填 `private_pem` 和 `public_pem`。仅 `live: true` | 可选字符串 `cid` 指定 1–10 位正整数渠道号。支持 API 建单、扫码和与[易支付 v2 跳转规范](https://pay.lanfucai.com/doc/pay_submit.html)及[结果通知](https://pay.lanfucai.com/doc/pay_notify.html)兼容的 RSA SHA-256 通道。需向商户平台确认 CNY 结算、签名算法和字段。未提供旧版 MD5 接口 |
| `usdt_网络名` | `merchant` 为 GMPay 商户 PID，`endpoint` 为商户 HTTPS 网关源站，`secret` 为商户 API 签名密钥，`callback_version: 2` 且 `live: true` | 可选 Epusdt GMPay 托管或站内收银。逐网络启用，使用 HMAC-SHA256 签名，按订单的人民币金额入账 |

所有通道的异步通知地址拼接规则为 `origin` 加 `/api/v2/pay/hook/通道键名`，例如 `https://panel.example.org:9800/api/v2/pay/hook/stripe`。易支付兼容 GET 异步通知，其他渠道使用 POST。微信、易支付 v2 和 Stripe 需保持服务器时间同步。支付宝、微信、易支付由下单请求提供通知地址，Stripe 和 PayPal 请在商户后台添加端点。

## 余额、直付与币种

余额购买在用户中心完成，不会生成外部付款。套餐直付要求同时开启用户与套餐、支付渠道和直付。成功后按原单开通或续费，不再从余额扣款。对账时可按支付单和关联业务单分别追踪收款、下发及补发状态。测试订单不产生真实权益。

微信可选 Native 扫码或 H5 手机网页。Stripe 与 PayPal 可在「收款规则」里选择商户已获准的币种，并填写每单位外币对应的人民币金额，最多八位小数。启用手续费时先按权益金额计算比例费用并四舍五入到分，加上固定费用后再按汇率换算，按通道币种精度四舍五入。以权益金额 100 元、费率 2%、固定费用 1 元、1 美元折合 7 元为例，实付金额为 14.71 美元，充值余额为 100 元。已创建订单沿用原金额和币种，修改汇率后须重新获取未提交的报价。

## 当面付、易支付和受信桥接

支付宝需先取得相应产品权限。在渠道收款规则中勾选「当面付扫码」。服务端发送 `alipay.trade.precreate`，核验平台 RSA2 签名覆盖的原始应答、订单号、可选金额和二维码域名，客户在本单展开「扫码支付」。查询通过 `alipay.trade.query`，仅成功终态允许结算。

易支付选择「网页跳转」或「API 下单」，可同时开放。指定 CID 包含在跳转或创建请求的签名中，更改 CID 需要重新启用。原生 v2 响应如回传 CID，必须与配置一致。API 只接受 RSA SHA-256 签名的同源或受支持支付平台链接和二维码，不执行网关返回的 HTML。服务端保存创建时的渠道交易号，并在异步通知、查单和重试时核对。

仅有旧版弱校验的系统须由商户提供可信网关，在网关侧用经认证的实收记录对账，再向 HopAxis 提供下列接口。选择「受信桥接模式」或设置 `bridge: true`，为桥接配置独立的密钥和 HTTPS 源站。网关不得直接将旧通知转换成成功通知。回调须先验签，再经桥接查单确认同一笔实收，失败时不入账。控制器不接收旧版密钥、MD5 回调或公开页面的到账状态。

- 易支付桥接沿用 v2 的 `/api/pay/submit`、`/api/pay/create`、`/api/pay/query` 及 RSA 通知。指定了 CID 时，创建响应、通知及查单结果都须在签名字段中回传相同 CID。查询必须含原 PID、支付方式、商户单号、交易号、金额、成功状态和新鲜时间戳，退款记录不能入账。
- GMPay 桥接沿用下文的建单与报价协议，另提供 HopAxis 扩展 `POST /hopaxis/v2/version`、`POST /hopaxis/v2/receipt`。两者请求均为 JSON 字符串字段 `pid`、`network`、`timestamp`（Unix 秒）、`nonce`、`operation`（分别为 `version`、`receipt`）、`callback_version`（字符串 2）。查单另含 `order_id`。排除 `signature` 后按字段名排序，按原值拼接 `k=v&k=v`，使用商户密钥 HMAC-SHA256，十六进制小写写入 `signature`。网关须核对签名、请求时间和随机值。版本响应原样带回请求字段并增加 `version`，未付查询增加 `status`（字符串 `pending`），重新签名。已付款查询直接返回下文完整的 v2 成功通知，金额、网络、地址、交易号须匹配原始报价和回调。
- 这些扩展需在商户侧部署。未提供可靠查单与独立认证的旧式商户不应启用。

## USDT 托管收银台

[ForwardX v2.3.312 支付指南](https://github.com/poouo/Forwardx/blob/v2.3.312/docs/guide/payments.md)列出 GM Pay / Epusdt。HopAxis 采用 [Epusdt 商户 API](https://github.com/GMWalletApp/epusdt/blob/master/wiki/API.md#callbacks) 的 **GMPay 签名回调 v2**，签名格式参照[官方 Python SDK 示例](https://github.com/GMWalletApp/epusdt/blob/master/sdk/python/gmpay_create_order.py)。网关软件版本号与回调版本号不同。仅支持 HMAC-SHA256 的网关也可能缺少签名字段 `network`。部署前请确认[网关构建](https://github.com/GMWalletApp/epusdt/blob/master/src/model/request/order_request.go)支持 `callback_version=2`，且实际回调包含已签名的网络。旧版回调、MD5、EPay 兼容入口均不能用于此通道。

1. 仅在所在地、业务及商户协议允许时启用。先在可信网关核对 PID、CNY 报价、网络上的 USDT 资产、收款地址和[严格到账核验](https://epusdt.com/zh/guide/intro)。网关负责链上确认和复核。HopAxis 不接收钱包密钥，不发起链上交易，也不独立扫描区块。
2. 将以下示例项加入商户文件的 `channels` 对象。示例使用不可解析的域名和空密钥，不能直接启用。`endpoint` 必须为收银台同源的 HTTPS 源站，不带末尾斜杠、路径或参数。`secret` 使用网关分配的专用密钥，至少 16 字节。切勿填写钱包私钥或助记词。

```json
{
  "usdt_tron": {
    "merchant": "1000",
    "endpoint": "https://cashier.invalid",
    "secret": "",
    "callback_version": 2,
    "live": true
  }
}
```

3. 每个网络单独配置一个键，可选 `usdt_tron`、`usdt_ethereum`、`usdt_binance`（BNB Smart Chain）、`usdt_polygon`、`usdt_solana`、`usdt_aptos`、`usdt_plasma`。重启后在管理页按网络逐项启用。示例回调路径为 `/api/v2/pay/hook/usdt_tron`。通道没有内置沙盒。配置中的 `callback_version` 是商户显式确认。回调可以额外包含已签名的数字 `callback_version: 2`，其他值或类型将被拒绝。面板无法自动识别忽略此参数的旧网关，请勿在不确定兼容性时开放收款。
4. 用户选择网络后，服务端按整数分提交 CNY 订单，金额需大于 0.01 元。下单接口和收银台初始化接口返回的订单、币种、报价、地址、有效期必须一致，收银台网络必须与选择相同。默认使用托管跳转，用户仅在自己的订单中看到精确 USDT 数量、入口截止时间及网关链接。链接到期或停用后刷新即隐藏，已复制的链接以网关状态为准。
5. **不要在收银台换链、换币或更改报价。** 若网络、代币或数量不符，请停止操作。已付款但尚未入账时请保留订单号，由管理员在原网关核对，避免重复支付。网关确认中或待复核时不会入账。

仅接受网关 POST 的签名 JSON 成功通知。控制器核对 PID、网络、USDT、商户订单号、网关交易号、人民币分值、精确代币数量和收款地址，并要求 `status=2` 与有效格式的链上交易哈希。交易哈希在该网络通道内去重。报价核验摘要保存在已有订单的 `reference` 字段。回调未携带法币币种，建单和收银台两处必须确认 CNY。签名不匹配或缺少网络时拒绝入账，不能用页面回跳、截图、手输哈希或公开查单结果补单。数据库临时故障会返回 503，允许网关重送。更换密钥前应处理完旧订单，面板只加载当前密钥。

## 站内展示 USDT 报价

站内收银默认关闭。管理员在「配置支付渠道」勾选已核验商户的网络和对应的「站内收银」，保存后对新订单生效。旧配置及已有托管订单仍走原有链接。切换商户身份须重新启用。停用网络或取消站内收银后，刷新订单会隐藏对应站内报价，已复制的内容无法撤回。

- 七个网络均可站内收银。TRON 核对前缀及 Base58Check，EVM 地址要求 `0x` 加 40 位十六进制字符，Solana 要求 Base58 解码后为 32 字节，Aptos 使用 `0x` 加 64 位十六进制字符，均排除零地址。格式检查无法证明地址归属，务必先核对网关。
- 配置和下单请求均须指定整数 `callback_version=2`。建单及收银台响应的 `data` 如回传该字段，必须为数字 2。部分网关不回显版本，不能通过响应推断其支持 v2。无论是否回显，结算仍要求原有严格签名字段及网络校验。
- 两次同源 HTTPS 查询均须确认报价。地址、网络、币种、金额、交易号或有效期核对失败则拒绝建单。精确数量按十进制字符串保存，最多 6 位小数，Binance 最多 18 位，超出有效精度直接拒绝。站内模式不要求商户提供跳转链接，如提供则仍须校验同源路径。
- 仅订单所属用户可在 `/pay` 看到待确认订单的 `address`、`usdt`、网络和截止时间。展开「收款地址二维码」或分别点击「复制地址」「复制数量」。二维码由控制器本机生成，只编码完整收款地址。扫码后请核对网络和地址，逐位填写精确数量。浏览器禁用剪贴板时手动复制。页面不会给出外跳链接或手动到账按钮。入口按本地和商户时限中较早者关闭，地址、二维码与复制按钮同步移除。支付后刷新订单查询，勿重复付款。

## 全局支付告警

在「配置支付渠道」中分别启用「收款告警」和「失败告警」，两个开关默认关闭。请先配置通知接收渠道。告警由通知模块钩子异步处理，未接入钩子时不会发送。仅正式渠道产生告警，告警不是对账凭证。

- 收款告警只在入账事务首次成功提交后触发，每分钟最多 10 条。重复通知、回滚和测试模式均不会产生收款告警。
- 失败告警覆盖建单失败、扣款确认异常、回调核验或处理失败。核验失败可能源于无效请求，不能据此判定用户付款失败。每渠道每类异常 5 分钟内仅提醒一次，全局每分钟最多 5 条。
- 消息仅含渠道、事件类别及可用的本地订单尾号，不含账户、金额、收款地址、流水、凭据或原始报文。限频在当前进程内生效，最多同时处理 4 条，超限跳过，支付模块不补发。告警不会改变结算结果。
- 管理接口 `POST /api/v2/payments/settings` 在原有字段之外支持 `inline`（已启用渠道键名数组）、`alert_paid` 和 `alert_failed`（布尔值）。老客户端省略字段时保留同一商户仍启用的站内设置及原告警开关。显式传 `inline: []` 关闭全部站内展示。管理端 `GET /api/v2/payments` 返回全局开关及各渠道的 `can_inline`、`inline`，缺省即关闭。

## 账户确认与换号

用户中心和充值页共用用户会话。多个标签页可能同时打开，充值页只接受打开表单时的账户。退出、改密或换号后，请从当前用户中心重新打开充值页。若切换账户前已经付款，请在原账户核对订单，避免重复支付。

1. 使用用户会话请求 `GET /api/v2/pay`。响应顶层的 `account` 是当前账户 ID。将其与表单一起保留，切勿在提交时用新会话的数据替换它。
2. `POST /api/v2/pay` 提交 JSON，必须原样带回 `account`。以下为请求格式示例。

```json
{
  "account": "ACCOUNT_ID_FROM_GET_PAY",
  "provider": "paypal",
  "cents": 505,
  "request_id": "pay_example_0001"
}
```

3. 缺少或留空 `account` 返回 400。账户与会话不符或会话失效返回 401，不建单、不联系支付渠道。账户字段仅用于核对用户意图。服务端在创建订单的事务内重新验证会话，并按会话确定订单归属。旧版调用方须同步更新。
4. PayPal 授权后，只有订单所有者明确确认时才能向 `POST /api/v2/pay/orders/{id}/confirm` 提交 `{}`。其他用户、非 PayPal 订单或不存在的订单均返回 404。已经完成的同一笔订单重复确认不会再次申请扣款。

充值页收到用户中心的会话变更通知、重新获得焦点或从浏览器缓存恢复时，会重新核对账户。页面隐藏时移除订单和收银台入口，核对通过后才恢复显示。收到 401、发现账户已变更或确认的订单不可见时，清除表单、付款链接、二维码和订单记录。旧请求随后返回也不能恢复旧账户的内容。已在其他页面打开的第三方收银台仍以网关状态为准。

## 数据和异常处理

- 单笔金额以整数分存储。服务端只接受已登录用户，用户 ID 取自当前会话。前端请求以 `request_id` 去重。相同用户每分钟最多创建六笔订单。
- 已验证的通知需匹配本地商户身份、渠道、订单和金额。渠道交易号有唯一约束。订单结算和账本入账在同一事务内提交。并发重送只增加一次余额，数据库失败会回滚并返回失败，允许渠道重试。
- 回到页面、查看订单或刷新状态均不会增加余额。关闭渠道后停止新单，已有可信回调继续处理。订单链接按商户与本地时限展示，隐藏链接不表示渠道已撤销订单。创建失败或回调延迟时，先查商户后台和面板订单，避免重复付款。用户与管理员页面分别展示最近 100 笔订单。若商户要求退款或出现争议，请人工对账处理。
- 使用 `HOPAXIS_PROFILE=full go test -p 2 -mod=readonly -race ./internal/payments ./internal/control -run 'Test(GMPay|Payment|Direct|AliScenes|EPay|Money|Stripe|RedirectProviders|WeChat|PayPal)'` 验证。测试使用临时密钥、本地 HTTPS 控制器及模拟网关。USDT 用例校验官方签名样例、报价和网络绑定、错单拒收、并发回调及实际账本变动，不会请求真实支付网关或发送资金。真实商户资质、部署版本和公网通知可达性需要部署方单独验收。
- 使用 `HOPAXIS_PROFILE=full HOPAXIS_TEST_PAYMENT_UI=chromium go test -p 2 -mod=readonly ./internal/control -run TestPaymentV24Browser` 验证本机临时控制器的配置、授权、自检、站内报价、到期清除和取消。也可把引擎改成 `webkit`。使用 `python3 scripts/test_payments.py --browser both` 做离线页面回归，需本机已有 Playwright、Chromium 或 Chrome 及 WebKit。脚本在内存中模拟页面请求，覆盖会话过期、跨标签换号、旧请求延迟返回和页面缓存恢复。

