# v2.2.0 增量开发 · 账户、交易与售后

基线为 `aba2308d13b362eb32a6024964bd349671afa4b9`。本页只记录 C01–C17 的增量、接口和隔离验收。测试使用临时目录、回环和协议替身，不产生真实收款、退款、提现、邮件或聊天投递。运行证据保存在 `bin/next-release/commerce/`。操作要求、子功能、复测指令和环境限制见各节与末尾核对表。

| 需求 | 已有基础 | 新增入口与验证 | 进度 |
| --- | --- | --- | --- |
| C01 | 门户密码注册、外部身份 | 验证邮箱、域名策略、通道测试、重发与并发 | 后端与隔离流程通过，外部通道用替身 |
| C02 | 登录限频和两步验证 | 图片与 Cap 验证、用途和会话隔离、防重放 | 后端与隔离流程通过，外部通道用替身 |
| C03 | 登录改密、消息绑定 | 验证邮箱及 Telegram 自助找回、凭据撤销 | 后端与隔离流程通过，外部通道用替身 |
| C04 | 多会话和退出 | 单设备接管、策略切换、所有登录来源 | 隔离验收通过 |
| C05 | 独立客户门户 | 管理员临时进入、只读和单独代操作授权、审计 | 隔离验收通过 |
| C06 | 余额购买、作业结算 | 固定套餐及自助权益在线直付、预占与失败补偿 | 真实节点联动通过，付款为签名替身 |
| C07 | 已有支付网关 | 费用、外币、场景、报价和币种快照 | 替身协议与浏览器通过 |
| C08 | 签名回调 | 四种渠道主动核对、补发、时限和商户隔离 | 主动核对和恢复替身通过 |
| C09 | 订单查询 | 预览、归档、取消预占及迟到付款处理 | 隔离事务、并发与浏览器通过 |
| C10 | 余额码和折扣码 | 批量套餐码、兑换、撤销、安全导出 | 500 码浏览器导出、并发、补偿和权限通过 |
| C11 | 上下架与定向购买 | 独立购买和续期策略、旧客权限 | 手动和自动续费、并发、旧版赠送通过 |
| C12 | 已售库存和预占 | 编辑、同步预览、分批下发、回执、重试与补偿 | 真实双入口掉线、控制器重启、补偿与重试通过 |
| C13 | 基本套餐信息 | 模板、纯文本、Markdown、安全 HTML 和预览 | 模板、导入、过滤与双浏览器一致性通过 |
| C14 | 签到和流量包 | 加权档位、赠量批次、到期、核销和签到防重 | 真实 ARM64 节点、独立赠量、重启和并发通过 |
| C15 | 邀请、返佣与提现 | 独立佣金、计提、转余额、提现、冲正与保护 | 双浏览器与独立佣金账务通过，打款使用模拟凭证 |
| C16 | 账单历史和 JSON | 管理员及客户 XLSX、筛选、汇总、权限与注入防护 | 5 万行、四币种、权限及双浏览器下载通过 |
| C17 | 现有工单工具 | 本人资源和诊断关联、消息偏好、双通道通知 | 四节点自测联动通过，通知使用受控替身 |

## 共同约束和联动

沿用现有 `commerce_accounts`、`commerce_subscriptions`、`commerce_orders`、`commerce_ledger`、支付单、工单与 KV，保持旧套餐固定落地和原有订阅版本保护。U04/U10 由专门的自助权益模块实现，挂接同一发放流程。B05 仅提供用户获权的脱敏诊断。B11 从实收口径取数，D01/D02 复用同一身份、订单和授权校验。管理端入口复用账户与计费，门户沿用同一客户身份。所有额外开关默认关闭。

`TestPaymentPrivilegedCommerceRoutes` 在隔离 HTTPS 控制器上检查 29 个管理路由。访客及两位客户各自收到 401，受限员工、只读令牌、写令牌、临时支持会话均收到 403。在同一浏览器同时存在主管理员、客户和有效支持会话的情况下，支持标签页访问 13 个涉及付款、认证、佣金、账单和工单等的门户端点仍被拒。退出后旧支持标识失效，主管理员和本人会话各自仍可用。见 `delivery-authority-race.log`。临时令牌、商户密钥和测试授权仅存在于隔离测试环境。

## 功能与操作

以下测试使用 `GOTOOLCHAIN=go1.26.12 GOPROXY=off GOMAXPROCS=2`，Go 并发限制为 `-p 2`。

### C01–C05 账户控制

管理员在「客户与计费 → 用户与套餐 → 设置」选择是否开放注册，在同页「账户安全策略」配置验证、恢复、设备与临时支持。新功能默认关闭。客户在 `/portal` 注册、登录、找回密码，登录后可验证或更换邮箱。管理端经 `GET/POST /api/v2/commerce/access` 读写带版本策略，更新时提交 `{policy, signout}`。配置修订会使待消费验证码和支持授权过期。可设置验证码有效期 60–1,800 秒、重发间隔 15–600 秒且短于有效期、最多验证 1–10 次。登录连续失败触发阈值可选 1–8 次，0 为关闭。

公开接口为 `GET /api/v2/portal/options`。验证码使用 `POST /api/v2/portal/security/code`，验证用途为 `register`、`recover` 或 `verify`。注册时将 `verification_id` 和 `verification_code` 一起提交到 `/portal/register`，找回与验证邮箱分别调用 `/portal/security/reset`、`/portal/security/verify`。客户不能用邮箱验证代替原两步验证。邮件测试为 `POST /api/v2/commerce/access/mail-test`，每管理会话每分钟至多三次。

- C01。邮箱白名单按完整域名比较，可单独包含子域，国际化域名请用 Punycode。新申请覆盖旧验证码，账号、邮箱、用途及原浏览器均需匹配。默认有效期 600 秒、重发间隔 60 秒、可验证 5 次。每连接来源每分钟至多 12 次申请，每邮箱每小时至多 12 次。现有账号不因注册策略变化失去登录权限。即使只启用注册邮箱验证、未启用邮箱找回，历史用户也会在 `/portal/options` 的 `verify_email` 开放时看到验证入口。开启 SMTP 通知通道后可在安全策略中发一封显式确认的测试邮件。仅主动选择 Google 注册时申请 `openid email`。使用 [Google OIDC](https://developers.google.com/identity/openid-connect/openid-connect) 和[邮箱归属校验](https://developers.google.com/identity/sign-in/android/backend-auth)验证签名、受众、随机数和时效，通过验证且属于 Gmail 或与组织域相符的地址可用于首次注册。外部身份按发行方和 subject 绑定。相同邮箱不会自动接管旧账号。
- C02。内置数字图片或外部 Cap，注册时启用和连续登录失败阈值分别设置。配置 `HOPAXIS_CAP_FILE` 指向 0600 或更严的 JSON 文件，含 `endpoint`（如 `https://captcha.example.org/sitekey/`）与 `secret`。按 [capd](https://capjs.js.org/guide/capd/) 开启自托管 [Widget 文件](https://capjs.js.org/guide/widget.html)。浏览器只在独立沙箱中加载该站点，服务端将用途和随机标识作为 action 调用 siteverify。必须允许沙箱组件访问站点，不能同时配置拒绝隔离框架的行为策略。服务错误不会变成验证通过。

  `POST /api/v2/portal/challenge` 签发三分钟内有效的挑战，另用 `GET /api/v2/portal/challenge/{kind}/{id}` 加载单张 PNG 或独立脚本沙箱。登录、密码注册和首次外部注册分别绑定 `login`、`register` 和 `signup` 用途及原浏览器。登录门槛按当前连接来源统计。图片含五位数字，使用数字键盘、可读标签和刷新后恢复焦点，仍需要目视辨认。需要非图形交互时可配置支持键盘操作的 Cap 站点。Cap 验证结果只接受当前挑战对应的沙箱窗口，服务端按原用途与编号向 siteverify 校验。
- C03。密码找回遵循 [OWASP 指引](https://cheatsheetseries.owasp.org/cheatsheets/Forgot_Password_Cheat_Sheet.html)。历史邮箱必须先经当前密码及已启用的第二因素确认后验证。Telegram 需要机器人私聊授权和仍然有效的绑定，历史只读绑定需要重新授权。找回密码会使旧会话失效，保留原有两步验证，用户必须重新登录。短期验证码仅在内存保存摘要，控制器重启后重新申请。
- C04。单设备策略启用时须显式确认注销所有已登录的客户会话。后续登录在同一事务完成两步验证、撤销其他会话和新建会话，适用于密码、第三方和机器人一次性网页登录。会话管理与转发来源限制互相独立。机器人一次性登录 `POST /api/v2/portal/login/once` 须先开通相应通道的个人命令和一次性登录，同时要求客户本人在门户确认同意。签发和兑换时都重新核对当前绑定、登录授权和账号状态。链接两分钟有效，单次消费。
- C05。在账号列表选择「进入门户」，填写原因。入口凭据一分钟内有效且一次消费，限定在发起人的管理员会话。实际支持会话至多五分钟，使用独立的 HttpOnly Cookie 和标签标识。新支持会话默认只读。策略允许后还需每次单独勾选普通自助规则操作。支付、提现、认证、导出与后台接口不接受支持身份。入口为 `POST /api/v2/commerce/support`。进入和退出使用 `/portal/support/enter`、`/portal/support/leave`。只允许显式授权的单条自助规则增改、启停、重启、复制或删除。禁止批量和按量签约。原管理员退出、策略撤回、账号冻结或安全状态变化均会使临时权限失效。

账户验收在隔离 HTTPS 控制器和独立 SQLite 进行，覆盖未登录访客、两个管理员会话与普通用户。测试命令如下。

```sh
export GOTOOLCHAIN=go1.26.12 GOPROXY=off GOMAXPROCS=2
go test -p 2 -mod=readonly -race ./internal/control ./internal/federation -run 'TestPortal(RegistrationProof|PolicyChallenges|CapProtocol|RecoveryAndVerifiedEmail|SingleSessionAndBot|TemporarySupport|GoogleExplicitSignup|FactorsAndAccountBinding)$|TestOIDCWithLocalProvider$'
HOPAXIS_TEST_COMMERCE_UI=webkit go test -p 2 -mod=readonly -count=1 -v ./internal/control -run '^TestCommerceAccessBrowser$'
HOPAXIS_TEST_COMMERCE_UI=chromium go test -p 2 -mod=readonly -count=1 -v ./internal/control -run '^TestCommerceAccessBrowser$'
```

`access-sessions.log` 与 `access-race.log` 验证 C01 域名边界、冷却、重发、并发、Google 首次注册及关闭注册，C02 图片和 Cap 的签发、消费、过期、用途拒绝、依赖故障及端点限频，C03 登录验证、邮箱变化、冻结、恢复与保留两步验证，C04 登录接管与机器人凭据，C05 临时账户隔离、授权收回和退出。签名 IdP 和 Cap 响应使用本地协议替身，未在真实外部账号上验证。邮件和私聊使用内存投递替身。浏览器的测试收件箱通过匿名管道读取，产品接口无法访问。`access-chromium.log`、`access-webkit.log` 与 `*-c01-access.png`、`*-c01-mobile-registration.png`、`*-c03-mobile-reset.png`、`*-c05-support.png` 展示注册、设备接管、临时支持和恢复流程。

### C06–C09 在线直付、查单和订单处理

**入口和最小授权**。管理员经「应用中心 → 用户与套餐、在线支付」启用模块。沿用[支付渠道私有文件](payments.md)配置，按商户在「支付渠道 → 配置渠道」选择允许的收款场景、费率、币种和查单开关。新增在线直付和主动查单均须显式开启。用户从「用户中心 → 选购套餐 → 在线直付」或 `/pay` 发起充值。配置文件或商户身份不匹配时拒绝新订单。已关闭新下单的旧商户凭据仍可验证原订单，替换为另一商户不得核对此前的订单。

**状态与补偿**。`POST /api/v2/pay/preview` 从当前客户身份计算报价。`POST /api/v2/pay` 重新核对报价、会员与套餐版本、优惠、授权、库存和原支付通道。请求示例中的值须替换为真实读取的本次值。

```json
{"account":"current-customer-id","provider":"alipay","request_id":"random-request-id","plan":"selected-plan-id","subscription_version":"0","scene":"page"}
```

提交时再带上预览返回的 `quote`。仅余额充值请求需要 `cents`。同一请求号不能复用于另一个金额或套餐。自助产品按配置原子预留端口段，固定产品为新订阅预占各入口共同可用的本地端口及对应 NAT 元组。库存、优惠和预留均能随取消或失败释放。余额购买沿用预扣和回退。套餐直付不会经过充值流水。支付单的 `status` 表示渠道收款，`delivery` 为发放阶段，业务订单及部署作业独立记录节点回执。自助产品没有派生规则时直接产生一份授权，不创建占位监听。

| 事件 | 核验及状态 |
| --- | --- |
| 创建、订单待付 | `creating`、`pending`，直付业务单为 `awaiting`。回跳只定位收款单，不确认到账 |
| 正式收款 | `paid` 及唯一渠道交易号。余额充值入账，套餐进入持久队列并过渡到 `deploying` 及 `completed` |
| 沙盒回执 | `sandbox`，测试状态可追溯，不记余额、不发放订阅 |
| 下发失败或原权益无法重新取得 | `manual` 及说明。保留实收，经管理员核对后用原价、原优惠、当前有效权限补发。没有外部退款请求 |
| 取消或 30 分钟本地超时 | 清除付款入口、释放预占。原核验记录保留，迟到收款仍可核对 |
| 归档 | 管理员先 `POST /payments/archive/preview` 提交 `ids`，再带预览凭据与 `confirm=true` 调用 `/payments/archive/apply`。两端点均以 `/api/v2` 为前缀。真实实收或处理中订单拒绝。恢复显示不重开收银台。迟到付款自动恢复显示 |

**金额与场景**。金额采用通道最小单位整数。比例手续费按人民币分乘基点后四舍五入，再加固定费用。汇率是收款币种每一单位折合的人民币元数，最多八位小数。以精确有理数将含费用的应付金额一次舍入为通道最小单位。每笔订单保留全部计算依据。PayPal 的 JPY、HUF、TWD 无小数位，Stripe 收款中的 TWD 和 HUF 按两位计算，JPY 按整元。可用清单以支付配置接口返回的 `currencies`、`options` 和商户开通范围为准。[PayPal 币种规则](https://developer.paypal.com/reference/currency-codes)和 [Stripe 币种与精度规则](https://docs.stripe.com/currencies)另有国家和支付方式限制。人民币余额只记权益价值。B11 实收按实际通道币种和到账时间汇总，新 GMPay 订单最多保留 18 位 USDT 小数。旧订单没有外币快照时只采用已有人民币记录。

| 通道 | 支持的操作 | 参考 |
| --- | --- | --- |
| 支付宝 | 电脑网站、手机网站、扫码预下单、RSA2 签名通知与主动核对 | [预创建](https://opendocs.alipay.com/open/02ekfg)和[交易查询](https://github.com/alipay/alipay-sdk-java-all/blob/master/v3/docs/AlipayTradeApi.md) |
| 微信支付 | Native、H5、v3 签名请求与响应、商户单号查单。H5 跳转限时五分钟 | [H5 下单](https://pay.wechatpay.cn/doc/v3/merchant/4012791834)和[主动查询](https://pay.wechatpay.cn/doc/v3/merchant/4012791900) |
| 易支付兼容 V2 | RSA 跳转、签名 API 下单及查单，仅接受受信 HTTPS 地址或二维码 | [下单](https://pay.lanfucai.com/doc/pay_create.html)和[查单](https://pay.lanfucai.com/doc/pay_query.html) |
| PayPal | 按原币订单、购买者显式确认扣款、已签名通知和只读查单。仅授权状态不能发货 | [Orders v2](https://developer.paypal.com/api/orders/v2) |
| Stripe、GMPay | 保留已验证回调。Stripe 核对商户和 Checkout Session，GMPay 保留网络、地址与精确报价校验 | [原有支付说明](payments.md) |

微信 H5 与易支付 API 使用请求连接对端地址，未信任浏览器提交的转发头。反代部署需先在商户侧确认实际终端地址要求。主动核对在创建时间起 7 天内分批进行，同一订单最短 30 秒间隔，自动失败逐次退避，最多每小时一次，控制器全局最多四个查询。管理员可在支付页对单笔重查，使用 `POST /api/v2/payments/orders/{id}/check` 以及空 JSON 对象。关闭新下单不会撤销历史订单核验。超过窗口的直付签名收款仍记录到账，转人工核对。`POST /api/v2/pay/orders/{id}/cancel` 只允许本人确认本地取消。`POST /api/v2/payments/orders/{id}/retry` 只允许管理员对已核收款和未发放订单再次核对。

**旧单查询**。管理员的 `GET /api/v2/payments` 每页最多 100 项，下一页带 `before=<next>`，按创建时间和记录顺序向前翻页。可改用 `?id=<完整支付单号>` 直接查单，两个参数不能并用。`can_query` 要求本机仍配置同一商户、同一运行模式及支持查询的适配器，并且订单处于可核对时段。客户在 `GET /api/v2/pay?id=<完整支付单号>` 只能看到本人未归档的记录，无法藉此读取商户交易号、他人的订单或恢复失效的付款链接。完整历史可从 C16 导出。

**漏回调与已释放优惠**。`TestPaymentPageAuthorization` 在 105 条记录间翻页，期间新写一条，原记录无重复或遗漏。`TestCommerceInquiryBrowser` 在关闭新交易后，从次页定位第一张订单，归档后客户查询不可见。管理员手动向签名替身核对一次，原订单恢复到账展示，原优惠仅核销一次，只生成一份授权。`TestPaymentLateCouponReuse` 使用原价 100 分、九折券和 10 分固定费用。首次订单待付时另一人用券被拒，归档释放后另一人成功支付 100 分。首单签名随后重复抵达，两笔实收各记一次。只给用券成功的一方发放，另一单转人工，未生成虚构退款。见 `payment-pages-and-released-coupon.log`、`payment-lookup-{chromium,webkit}.log`、`*-c08-signed-recovery.png` 和 `*-c09-previous-page.png`。

**隔离验证**。`payment-protocols.log` 含四种查询适配、异步签名、错误商户、错误金额、支付场景和外币。`direct-flow.log`、`pay-late-fixed.log` 验证不重复发放、并发最后一席、优惠数量、取消后迟到收款、库存不足后人工补发、归档竞态、查单先到或后到、7 天边界和无伪退款。`payment-webkit.log`、`payment-chromium.log` 与 `*-c06-*.png`、`*-c07-channel.png`、`*-c09-preview.png` 验证实际支付页面和控制器，部署回执为受控测试夹具。支付协议使用临时签名与隔离替身，未接入真实商户或官方沙盒。

```sh
go test -p 2 -mod=readonly -count=1 ./internal/payments
go test -p 2 -mod=readonly -count=1 ./internal/control -run 'TestDirect|TestPayment'
HOPAXIS_TEST_COMMERCE_UI=webkit go test -p 2 -mod=readonly -count=1 ./internal/control -run '^TestCommercePaymentBrowser$'
python3 -B scripts/test_payments.py --browser both
```

### C01 → C06 → U04 → U05 真实转发验证

仅在已有本机 Docker 引擎、匹配的 `node:24-bookworm-slim` 镜像、Playwright、OpenSSL 和隔离测试权限的开发环境运行。下例为 ARM64。本机临时构建后，控制器、真实 Node、两个临时回显服务都位于禁止外网路由的专用网络内。邮箱通过隔离 SMTP 和 STARTTLS 测试。商户密钥临时生成，回调本地签名，未访问真实付款页面。

```sh
mkdir -p bin/next-release/commerce
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -p 2 -mod=readonly -buildvcs=false \
  -o bin/next-release/commerce/hopaxis-arm64 ./cmd/hopaxis
python3 -B scripts/test_commerce_self_journey.py --binary bin/next-release/commerce/hopaxis-arm64 --browser webkit
```

本次 WebKit 实验在没有任何固定落地选项时通过邮箱验证注册、登录、购买自助权益、自动分配端口和编辑目标。两份相同签名通知只创建一份有效订阅，零余额流水，零占位服务。入口 20001 在目标从 8443 改到 443 时保持不变，TCP 和 UDP 的四次应答均匹配随机测试载荷。已上报用量从 32,879 字节增至 65,756 字节。见 `webkit-journey.json`、`webkit-journey-*.png` 和 `commerce-live-usage.log`。Chromium 同流程亦已通过。

另一组 `scripts/test_selfservice_paid_live.py` 在 Chromium 和 WebKit 各提交两份相同签名付款通知，仅产生一份 1.50 元的自助订阅，余额流水为零。预留 20001、20002，另一账号无法占用。在 SSE 下从 A 的 8443 改为 A 的 443，再切回轮询改为 B 的 443。入口始终为 20001，实际 TCP 与 UDP 均匹配。授权池 134,217,728 字节，累计 32,879 → 65,756 → 98,633，最终余 134,119,095 字节。零余额续费被拒绝，增加 500 分后续费只扣 150 分，余额 350 分。赠送后个人暂停不解除，停止订阅后释放端口和实时查看权限。证据在 `bin/next-release/self/paid-live-{chromium,webkit}/` 的 `results.json`、`requests.json` 与页面截图。


## C10 批量券码

从「用户与套餐 → 流水与券码 → 批量发放券码」选择余额、抵扣或套餐，支持 1–500 个随机码或逐行自定义。余额与套餐码每码可供 1–10,000 个不同账号使用，同账号限用一次。抵扣码支持总次数和每户次数分别设为不限，见[抵扣规则](commerce.md#券码邀请与工单)。自定义码区分大小写，使用 12–96 位英文字母、数字、下划线或短横线，首字符不能为短横线。输入时间按当前浏览器时区解释，保存为 UTC 时间戳，截止时刻即失效。

- 管理员调用 `POST /api/v2/commerce/codes/issue`。相同请求编号只返回原批次摘要。多个自定义码在同一事务校验，有重复则整批撤销。服务器长期保存验码摘要和套餐版本、期限、剩余次数，不再提供明文查询。生成成功后可在本次窗口复制、下载纯文本，文件按敏感资料保存。意外关闭请撤销并重发。
- `GET /api/v2/commerce/codes` 按 `batch`、`kind`、`state` 和 `before` 过滤。每页最多 100 项，大量不匹配时仍可继续翻页。`POST /api/v2/commerce/codes/revoke` 带 `ids`、`key` 与 `confirm=true`，撤销后不影响已发放权益。
- 门户「兑换」先调用 `POST /api/v2/portal/codes/preview`，再通过现有 `POST /api/v2/portal/action` 以 `action=redeem`、`account`、`key`、`coupon` 和 `subscription_version` 确认。套餐码可指定天数或套餐周期数。新购与续费均按持有人的当前授权、库存与发码版本校验，未到期的在用订阅可沿用原名额。下发失败回退后，使用新请求编号可重试。抵扣码在购买时使用。
- `go test -p 2 -mod=readonly -count=1 ./internal/control -run '^TestCommerceVoucher'`。WebKit 与 Chromium 另设置 `HOPAXIS_TEST_COMMERCE_UI` 为 `webkit` 或 `chromium`。`voucher-flow-guarded.log`、`voucher-webkit.log`、`voucher-chromium.log` 记录真实 TLS 测试接口、500 码 TXT、兑换 45 天、自助权益、批量撤销、同一名额竞争、补偿和受限账号。回执使用隔离夹具，未将券码外发。


## C11 至 C13 套餐销售、版本与商店说明

**C11**　在「用户与套餐 → 套餐」创建或编辑时启用「单独设置销售与续期权限」。关闭「商店展示」和「允许新购」、保留「允许续费」即为老客续费模式。下架会关闭新购和续期，不停用原订阅。公开范围和账户详情中的专属授权决定普通购买人，最初通过赠送、兑换开通的订阅可分别授予自续权限。已取消后重购按新购处理。已过期订阅可配置是否允许续费，重新使用库存。在用名额模式允许有效期内续期，累计售出模式继续按期扣库存。旧套餐未指定新策略时保留原上架及账户授权语义。旧版没有来源记录时按上次停用后的第一笔成功订单恢复来源。

**C12**　管理员用 `POST /api/v2/commerce/plans/{id}/preview` 提交原套餐版本、当前目录版本、请求编号、完整配置和 `mode`。五分钟内在原管理员会话通过 `/apply` 提交相同内容及预览凭据。重新计算范围后才接受确认。`future` 仅将新资源用于后续新购。老订阅续期按当前价和周期重新确认，继续使用已有资源、端口与限额。`sync` 逐户预演并后台分批应用。价格或周期改变会清除对应的自动续费同意记录，变更前显示受影响数量。绑定旧套餐版本且未用完的套餐码须按提示重新发放。已变更版本的普通购买和赠送必须同时提交 `plan_version`。库存补货沿用原有独立操作。

- 查看「版本与进度」或 `GET /api/v2/commerce/plans/{id}/batches`，可指定 `batch`、`offset`，每页 50 户，最近 32 个批次可切换。待发送项和未确认项独立持久化。每次后台处理最多 8 项，全局沿用单个下发作业。未收到回执时持续显示未确认。失败且已回退的项目可按账户重试。已成功的项目在没有后续交易或改线冲突时可预览并补偿恢复原权益。入口为 `/batches/{batch}/preview` 和 `/apply`，动作 `retry` 或 `restore`。不会触发外部退款或增加订阅期限。
- 预览包含账号、订阅编号、原套餐版本、规则、预计端口、暂停情况、期限、速率、额度、统计方向、倍率及重置周期。涉及权益、权限缩减、端口和续费授权的变更需要明确确认。变更被暂停的授权或使用中计量口径、迁出带额度的入口、已有独立限制、资源冲突等会保留原配置，并要求另行核对。已过期项目不会自动重开。仍在使用按量计费的套餐需先完成结算，才能迁移资源。

另有 `scripts/test_commerce_plan_live.py` 的真实离线验证。两台 Linux Node 进程、独立 mTLS 身份、两个固定回环入口与受控回显服务在同一本地隔离 Docker 环境。第一轮使用两组不相交端口池，购买被拒绝。改用不同回环地址和相交端口池后购买成功。两台 Node 均使用业务端口 20001。老订阅 8 Mbit/s，后续购买改为 12 后老订阅保持 8。关闭新购后另一账户伪造购买被拒绝。同步改为 16 时关闭第二台 Node，页面保留未确认状态。强制中断测试控制器并重启后，批次和原订单编号不变。重连后两台均生效，再逐户补偿恢复到原 8。三轮真实 TCP、UDP 回显累计 65,758 → 131,516 → 197,274 字节。只发生首次 150 分余额扣款，700 分余 550 分，期限不变。脚本使用已授权的余额调账，不调用支付商户。见 `plan-live-{chromium,webkit}-delivery.log`、`plan-live-{chromium,webkit}/result.json` 和该目录下的预演、掉线、重连与补偿截图。复测用上文 Linux 构建，运行 `python3 -B scripts/test_commerce_plan_live.py --binary bin/next-release/commerce/hopaxis-arm64 --browser chromium`，亦可指定 `webkit`。

**C13**　编辑器「套餐说明与预览」支持纯文本、Markdown 子集、HTML 和本地 UTF-8 文件，最大 16 KiB。支持标题、列表、文字强调、代码、表格和 HTTPS 链接。服务端只输出允许的内容结构，不传原始 HTML 给客户。链接显示实际主机、拒绝凭据及危险协议，使用无来源和隔离新窗口。商店和管理预览共用过滤及渲染，真实价格和权益另从套餐配置读取。最多 64 个管理员模板，模板内容复制到编辑器，修改或移除模板不改变已发布套餐。管理接口为 `GET/POST /api/v2/commerce/descriptions` 和 `POST /api/v2/commerce/descriptions/preview`。

证据含 `plan-contract.log`、`description-inert.log`、`plans-webkit.log`、`shop-chromium.log`、`legacy-portal.log` 及 `*-c12-impact.png`、`*-c13-import.png`、`*-c13-store-mobile.png`。覆盖同一订阅开通与续期、旧版来源、并发限制、进程内预览缓存丢失后恢复、两个账户中一户失败回退后重试、旧权益补偿、模板版本冲突、恶意链接、超长说明及实际 320 像素门户。测试使用两份临时浏览器会话、真实 TLS 控制器和受控节点回执。固定权益与自助规则真实转发实验见上文。

```sh
go test -p 2 -mod=readonly -count=1 ./internal/control -run '^TestCommerce(Plan|Description|Rollback)'
HOPAXIS_TEST_COMMERCE_UI=webkit go test -p 2 -mod=readonly -count=1 ./internal/control -run '^TestCommercePlanBrowser$'
python3 -B internal/commerce/testdata/confirmation.py bin/next-release/commerce/hopaxis
python3 -B internal/commerce/testdata/portal_views.py bin/next-release/commerce/hopaxis
```


## C14 加权签到与独立赠量

在「续费与加量」中逐个指定套餐。原固定和单区间规则保持兼容。新档位包含最小值、最大值、整数权重。最多 16 档，零权重不参与抽取，全部为零无法保存。首日与最后活动日为北京时间的闭区间。每天同一账户只有一个可成功的签到名额。相同账号与日期使用稳定抽样，切换套餐、页面刷新或失败回退不能重抽。`POST /api/v2/commerce/renewals` 保存指定套餐的 `checkin_tiers`、`checkin_start`、`checkin_end`、`checkin_validity` 和 `checkin_months`。`GET /api/v2/portal/renewals` 查看可用选项和最近 400 笔账号签到订单。领取时 `POST` 同路径，提交服务端给出的日密钥、规则与订阅版本、套餐、本人账号和订阅到期时间。

- 沿用原规则时，赠量仅在到期前最后一个流量周期中领取，停用或续费后失效。选择 `cycle` 时，赠量到首次额度重置或订阅原到期日中较早的一刻失效。选择 `months` 时，有效期为领取后 1–12 个自然月，按北京时间的相同时刻计算，短月取月末。独立赠量保留到自身截止日，不能延长订阅。停用后重新购买不继承已取消的赠量。
- 每份策略最多 400 个独立赠量批次。先用基础额度，再按最早失效顺序使用独立批次。独立期限仅对协商了 `bonus-quota-v1` 的入口开放。固定套餐按每个入口独立记账，客户看到各入口最低剩余值，缺少回执时标注待确认。共享权益按授权池扣减，不按规则重复发放。共享租约在批次截止时本地撤回未花额度，同周期消耗高水位不重置。跨周期尚未确认的赠量租约保守预留，单列数量，不冒充已上报用量。Node 使用本地 SQLite 将流量高水位和赠量切期一起提交，旧配置不启用新逻辑。

共享池隔离测试 `TestSharedBonusSegments` 给出可复核的小额示例。基础 100 字节，两个批次分别赠 30、40 字节。用完基础后，累计可用上限从 100 增至 170。已上报累计 120 时，首批尚余 10 字节，首批到期后上限降到 160。入口离线后跨周期，尚未核销的 40 字节列为待确认，新周期只给 100 字节基础额度。手动重放旧租约不会重新获得这 40 字节。

`bonus-node.log`、`bonus-shared.log`、`bonus-weighted.log`、`bonus-ui-webkit.log` 覆盖断线、重启、月底、闰日、个人多套餐并发、旧节点拒绝、同一订阅续期、单区间兼容和真实浏览器。交付版 Chromium、WebKit 在 `delivery-bonus/*-journey.json` 均记录 ARM64 Linux Node 真实 mTLS、TCP、UDP 及目标变更。基础额度 65,536 字节，使用 65,756 字节，1,048,576 字节赠量余 1,048,356 字节。按前文编译后执行 `python3 -B scripts/test_commerce_self_journey.py --binary bin/next-release/commerce/hopaxis-arm64 --browser webkit --work bin/next-release/commerce/delivery-bonus --bonus`。时间边界通过受控时钟测试，无需更改宿主时间。

## C15 独立推广佣金

「用户与套餐 → 返佣提现」中选择原有余额返佣或人民币在线套餐实付。可配置默认比例、首单或持续计佣、确认天数、最低提现、是否可转入余额、是否接受提现。选定推广账户后可设置个人比例，0% 与继承默认值分开保存。客户「邀请奖励」可创建具名邀请码、复制邀请链接、下载二维码或撤销附加码。撤销立即释放有效名额，保留已建立的邀请关系。有效附加码上限默认 64，支持全局设置及单户覆盖。每户保留最多 64 条附加码记录，记录满时新建会移除最早的已撤销记录。

- 新模式下，正式在线套餐完成支付并成功发放才计佣。基数为折扣后实收人民币分，含实际收取的手续费，按快照中的基点向下取整。首单按该购买人第一笔完成的人民币在线套餐计算，旧单不补发。外币、USDT、单独充值、余额购买、测试单、赠送、兑换、下发失败均不计入此模式。同一笔收款的重试沿用原始条款。待确认额度在到期后转为可用。
- 佣金转余额需客户明确提交。提现申请从佣金预留，管理员审核通过后才可按需查看完整收款资料。实际付款由管理员另行办理，登记可给申请人核对的真实打款流水号后完成确认。驳回释放预留。收款资料和打款凭证按账号、申请和金额绑定加密，列表仅显示尾号。审批和查看写入审计。处理完毕移除收款资料密文，保留加密凭证。启用提现前，单独设置 `HOPAXIS_COMMISSION_KEY_FILE` 指向恰好 32 个随机字节的私有普通文件，权限 0600 或更严。请独立安全备份密钥，迁移目标只有在确认权限后才可读取原凭证，丢失密钥不能从数据库还原。
- 已确认或未确认的佣金均可核对原业务单后整笔冲正。已提现或转余额时，负数只记入佣金账户，后续佣金先抵扣。冲正不修改普通余额、外部收款状态或订阅，外部退款另行核实处理。
- 管理端 `GET/POST /api/v2/commerce/commissions`，客户 `GET/POST /api/v2/portal/commissions`。客户须提交本人 `account`。按 `before` 继续每页 50 条流水。写入带 `action`、`key`、`confirm` 及数据版本。管理员操作包括 `policy`、`invite_limit`、`rate`、`approve`、`reject`、`paid`、`reverse`，客户包括 `invite`、`revoke`、`transfer`、`withdraw`。查看收款人 `reveal` 仅管理员可用，`evidence` 只允许该客户本人和管理员。启用两步验证时转余额和申请提现还需有效动态码或未使用的恢复码。

`commission-ledger.log`、`commission-ui-webkit.log` 和 `account-shop-chromium.log` 覆盖签名收款替身、手续费、重复通知、首单、持续、个人零比例、跨确认期、并发预留、驳回、转余额、重复审核、受保护的打款凭证和负佣金抵扣。模拟 11 分佣金转入普通余额 4 分、登记提现 6 分，冲正后可用佣金为 −10 分。下一笔 11 分入账后恢复 1 分，普通余额无扣款。未进行真实转账。可复跑 `go test -p 2 -mod=readonly -count=1 ./internal/control -run '^TestCommerceCommission'`。

## C16 Excel 账单

管理员入口为「用户与套餐 → 流水与券码 → 导出 Excel 账单」，客户从「账单与导出」进入。保留原 JSON 导出。预览 `POST /api/v2/commerce/statements/preview` 或 `/api/v2/portal/statements/preview`，然后同一会话向 `/export` 提交相同的 `account`、`type`、`from`、`to`、`kind`、`state`、`currency`、`language`、可选人民币金额范围和 `preview`。客户必须是本人，管理员临时支持会话不可使用。授权有效五分钟且只可下载一次。若记录变动须重新预览。预览及下载各用同一数据库内的一致性读事务，释放事务后才压缩工作簿，临时文件创建后立即解除目录项。

- UTC 日期含首尾两天，支付按结算日，未付单按创建日，订阅按订单创建日，其余按记账日。余额及订阅金额范围单位为人民币分。工作簿按条件包含汇总、支付、余额、订阅和佣金。支付汇总的正式已到账金额按收款币种统计，其他工作表不重复计入。超过 15 位有效数字的金额和完整订单编号以文本保存，避免舍入。无外部链接或公式，用户文本单元格为内联字符串。工作表冻结标题、有筛选和金额格式，满页后自动续表。
- `statement-flow.log` 核对五万行流水与合计 500 元、人民币、美元、日元、18 位小数 USDT、空结果、越权、过期、重复下载和预览后变更。`statements-ui-webkit-fixed.log` 与 `account-shop-chromium.log` 记录真实浏览器下载和独立 Python ZIP/XML 逐表读取，未启动桌面版 Excel。可复跑 `go test -p 2 -mod=readonly -count=1 ./internal/commerce/xlsx ./internal/control -run '^Test(Book|CommerceStatement)'`。浏览器测试另设置 `HOPAXIS_TEST_COMMERCE_UI=webkit` 或 `chromium`。
- [D03 合并对账](next-merge.md#隔离验收与证据)将签名替身付款、折扣续费、兑换、返佣与冲正、入口与主机用量校正一起核对，逐币种比对 C16、B11 与账本。原始 USD、JPY、USDT 金额未换算成附加人民币收入。见 `merge-bridge-reversal-xlsx.log` 和 `TestMergeReceiptBook-all.xlsx`。

### 大账单导出耗时与并发

`TestCommerceStatementLarge` 准备 50,000 条金额均为 1 分、备注均为 `=1+1` 的测试流水。按账号、类型、收入和金额同时筛选，预览合计 500.00 CNY，随后用同一会话下载。导出的订单号与备注按文本保存。测试流式检查工作表，另以 Python ZIP 和 XML 逐行核实所有金额、累计值、备注、冻结行和筛选范围，未发现公式或外链。

| 本机 SQLite | 预览 | 导出 | 两次请求合计 | 含下载后工作表核验 | 采样 Go 堆对象 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 普通测试构建 | 163 ms | 529 ms | 693 ms | 778 ms | 3.76 → 9.54 MiB |
| 竞态检测构建 | 3.123 s | 10.542 s | 13.665 s | 15.446 s | 3.85 → 11.83 MiB |

时长按阶段分别取整，采样间隔 20 ms，包含同进程 TLS 测试客户端的完整响应缓冲。普通构建生成的 XLSX 为 1,988,485 字节。普通金额、权限、5 万行和 WAL 四例整个测试进程最大常驻集约 61.44 MiB，包含启动、账户夹具与数据库。堆增量和常驻集不等同。以上仅为本机一次测量，CPU 调度和其他负载会影响结果，不用于承诺生产耗时或并发容量。

SQLite 使用独立只读 WAL 快照。`TestCommerceStatementWALSnapshot` 在读取首块期间另写一条流水，普通构建耗时 109 µs，竞态构建 625 µs。原快照仍为 1,000 条，新快照为 1,001 条。外部主库使用原主库会话的可重复读只读事务，扫描期间仍占用该连接。两种模式都在压缩前释放事务，不在数据库事务中等待下载。

初次大批并行竞态运行时，5 万行导出超过通用测试客户端 15 秒等待上限。同一轮的机器人登录夹具也因客户端 15 秒超时失败，单独复测两个通道均通过。大账单测试现仅给本例的两次请求使用控制器现有 4 分钟生成预算，控制器写响应仍限 5 分钟。首轮 WAL 测试多统计了夹具自带的开户入账，现已限定于本次 1 分流水。复测见 `delivery-bill-verified.log`、`delivery-bill-race-verified.log`、`delivery-bill-xml.log` 及 `TestCommerceStatementLarge-ledger.xlsx`。

```sh
mkdir -p bin/next-release/commerce
HOPAXIS_STATEMENT_EVIDENCE=1 go test -p 2 -mod=readonly -count=1 \
  -v ./internal/control -run '^TestCommerceStatement(Large|WALSnapshot|Amounts|Permissions)$'
go test -p 2 -mod=readonly -count=1 -timeout=12m -race -v ./internal/control \
  -run '^Test(CommerceStatement(Large|WALSnapshot|Amounts|Permissions)|PortalBotConsentRechecked)$'
```


## C17 工单引用与通知

「用户中心 → 工单 → 提交工单」选择本人订阅、规则、入口端口或预留段、线路、隧道、转发组和按量服务的安全引用。门户只收到按账号计算的引用编号、种类和别名，不收到成员主机、隧道密钥、落地或拓扑。资源移除或授权撤销后，旧工单保留原文并显示引用已失效。客户自测可以直接打开工单草稿，确认是否附带脱敏摘要。自测结果必须属于同一账号及规则，授权、结果有效期和配置绑定均需再次核对。

- `POST /api/v2/portal/tickets` 使用 `action=resources` 加本人 `account` 获取可关联资源。附自测时传本人 `service` 和 `diagnosis` 以预览。创建时传返回的 `resource` 及可选 `diagnosis`，不能同时提交旧版 `plan`。原有附件、草稿、指派、内部备注、快捷回复、关闭、重开和评价继续可用。
- 管理台「工单推送设置」与客户「工单通知偏好」默认关闭。`POST /api/v2/commerce/tickets` 或 `/api/v2/portal/tickets` 用 `action=preferences` 读取，带 `preferences`、当前版本和开启的通道保存。沿用机器人应用、单独授权的管理员私聊地址和客户绑定。换绑后须重新授权。通知仅包含固定事件和短工单号，不含主题、正文、附件、备注、诊断详情及联系方式。队列重试前再次校验通道、应用、当前绑定和个人偏好。
- `ticket-integrations-fixed.log`、`ticket-legacy-browser.log`、`ticket-ui-webkit.log` 验证别名权限、过期诊断、重试、撤销授权、附件、未读数和移动页面。`scripts/test_customer_diagnosis.py` 的四节点 Chromium 联验见 `bin/next-release/self/diagnosis-chromium/`。Telegram 和 Discord 使用隔离 HTTP 替身，未送达真实用户。回归命令包括 `go test -p 2 -mod=readonly -count=1 ./internal/control -run '^TestTicket'` 与 `HOPAXIS_TEST_COMMERCE_UI=webkit go test -p 2 -mod=readonly -count=1 ./internal/control -run '^TestCommerceTicketBrowser$'`。

## 从原版分步升级与回退

先在隔离副本核对控制器公钥指纹、账户、活动监听、余额、账单与当前版本，再备份正式主库、数据目录及独立密钥。先更新控制器，保留旧 Node，检查既有规则和凭据仍工作。逐批更新入口。新策略初始关闭，使用独立赠量前需相应入口协商 `bonus-quota-v1`。控制器沿用原业务表与 KV，支持的 Node 在本地 SQLite 按需增加 `listener_bonus` 以保存每一批赠量的核销。原始用户及订阅无需重新注册或再购买。

`scripts/test_commerce_upgrade.py` 先运行基线的 Linux ARM64 控制器和 Node。旧控制器创建固定落地规则、余额订阅、折扣券、余额码和工单。保留原目录升级控制器，继续使用旧 Node，再单独升级 Node。混合阶段验证原会话、工单、身份与监听保留。自助固定规则沿用端口 20001，余额订阅沿用 20002。TCP、UDP 回显均匹配，采样用量由 32,808 增至 65,687 字节。采样时点影响读数，验收要求已用量递增。原余额 1,000 分购买扣 150 分，旧余额码重复提交仅增加 25 分，旧九折券续期扣 135 分。第一次改价时旧表单及赠送被拒绝，新客无权看到或购买此套餐。老客重新确认后按 175 分续期，原有资源保留。最终 565 分，C16 共 3 笔订阅单、5 条余额流水、0 笔在线支付，未新增重复交易。启用单设备时还验证了显式注销，启用后降级检查返回阻断。证据为 `legacy-upgrade-delivery.log` 和 `commerce-upgrade.json`。

第一次回归发现，未标注版本的原套餐首次编辑后仍可能接受旧页面直接下单。`commerce_plan_edit.go` 与 `commerce_plan_sync.go` 现将未编辑的原记录视为第一版，首次修改发布第二版。未修改的原订单可按旧协议提交，编辑后要求重新读取套餐版本。`legacy-plan-first-edit.log` 记录修复前的意外成功响应，`legacy-plan-first-edit-fixed.log` 和混合版本实验均已复测。

另一次原版账单回归发现，个别历史摘要仅保留表内套餐编号和名称，正文没有套餐编号。旧流程在查询可购买性时按空编号查表，导致已登录用户的 `/portal/state` 返回 404。`commerce_api.go` 的客户视图现仅保留行编号和历史名称，不产生销售资格。`TestCommercePlanLegacyLabel` 验证余额购买、赠送和直付报价均被拒绝，未新增收款或订阅单。`TestPortalLedgerBrowser` 在两个浏览器分别完成 261 条历史流水与订单、UTC 过滤、4 次 JSON 导出，验证跨标签切换和混合账户数据拒绝。原有库存测试同批通过。见 `delivery-ledger-diagnostic.log`、`delivery-legacy-label.log`、`delivery-label-race.log` 与 `delivery-inventory-ledger-fixed.log`。

使用已有工具链和本机镜像，在仓库根目录运行以下脚本。`qa` 是独立临时目录。原始归档只解包至新目录，不会切换本地分支。

```sh
export GOTOOLCHAIN=go1.26.12 GOPROXY=off GOMAXPROCS=2
umask 077
mkdir -p bin/next-release/commerce
qa=$(mktemp -d "$PWD/bin/next-release/commerce/upgrade.XXXXXXXX")
mkdir "$qa/baseline"
git archive --format=tar aba2308d13b362eb32a6024964bd349671afa4b9 |
  tar -xf - -C "$qa/baseline"
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -C "$qa/baseline" -p 2 \
  -mod=readonly -buildvcs=false -ldflags="-X main.version=v2.2.0" \
  -o "$qa/commerce-v220-linux" ./cmd/hopaxis
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -p 2 \
  -mod=readonly -buildvcs=false -o "$qa/commerce-next-linux" ./cmd/hopaxis
python3 -B scripts/test_commerce_upgrade.py --binary "$qa/commerce-next-linux" \
  --previous "$qa/commerce-v220-linux" --work "$qa"
```

### 停用与兼容性检查

主管理员在更新中心检查 `GET /api/v2/updates/compatibility` 的 `blocking`。`commerce_rollback.go` 直接检查同一数据库快照，不执行外部查询或结算。以下项目按实际使用情况处理。

1. 停止新增业务，关闭受邮箱或挑战限制的注册，退出临时支持，核查单设备与登录保护。未能在旧版保留访问边界时继续使用新版。
2. 停用直付和使用新场景、费用、外币或主动查询的收款渠道。保留旧商户核验材料，逐笔确认实收与交付、迟到款、未完业务单、人工补发及余额。使用新结算语义的未付单即使已本地取消也要等待 7 天恢复窗口结束。仍可收款的外部订单须在商户侧单独处理。
3. 等待同步、下发与补偿完成，下架采用独立销售权限和自助授权的套餐。迁移保留旧版资源的订阅，结清或迁移自助权益。撤销未生效和未用完的套餐券，或等待自然到期。停用新签到策略，核对赠量和共享租约，确认入口已收到回执。
4. 核实未结佣金、负数余额、预留、待审核提现和实际打款，结清后切回原返佣模式。保留加密凭据所需独立密钥。
5. 如发生受限资料合并，遵循 [D03 的备份与回退流程](next-merge.md)。先单独保存新交易和差异，禁止覆盖已发生的收款或重放回调。重新检查全部阻断项。在隔离恢复副本核对身份、账本和转发前，不允许旧写入端接管。

### 双浏览器交付回归

最终控制器集成回归见 `delivery-controller-final.log`。107 个常规用例通过。15 个需单独开启的用例均在独立环境运行，其中 14 个浏览器用例在 Chromium 和 WebKit 各通过一遍，共 28 次，另一个外部主库用例分别在 MySQL 和 PostgreSQL 通过。`delivery-final-ui.log` 记录每个引擎的 12 个账户与交易场景，`delivery-inventory-ledger-fixed.log` 记录原有库存与 JSON 账单两项，`delivery-merge-external.log` 记录外部主库。测试控制器使用自签发的临时 TLS 证书，浏览器拒绝未信任证书时服务端会记录部分握手失败。业务断言通过独立测试浏览器上下文的 HTTPS 请求完成。

`TestCommerceEnglishBrowser` 检查中英文切换保留输入及业务名称，修复零折扣字段省略时的 `¥NaN`，显示 `¥0.00`，实际报价仍是 CNY 1.10。`TestCommercePolicyBrowser` 验证只要求邮箱时的旧账号验证入口、未配置工单通道时的禁用状态、加权领取、权重保留和同步影响。领取后重新获取目录再提交影响预览。`delivery-i18n.log` 另以固定响应覆盖 320、360、1360 像素及旧支付界面的切换、过期登录和订单归属。

```sh
for browser in chromium webkit
do
  HOPAXIS_TEST_COMMERCE_UI="$browser" go test -p 2 -count=1 -mod=readonly \
    -v ./internal/control \
    -run '^TestCommerce(Access|Payment|Voucher|Plan|Commission|Statement|Reward|Ticket|English|Cap|Inquiry|Policy)Browser$'
done
python3 -B scripts/test_i18n.py --browser both
python3 -B scripts/test_next_i18n.py --browser both
python3 -B scripts/test_payments.py --browser both
```

原有历史、库存及分账回归可按下列命令复测。`TestCommerceFinalHistory` 的大客户使用 100,000 笔订阅和 100,000 条扣费记录，两类历史分别分 400 页导出，逐项核对顺序和金额。另一个账户各有 100 条，不能借用大客户的导出游标。初次扫描 100,000 条按量历史耗时约 221 ms，十次两日检查中位耗时约 0.6 ms，十次完整检查中位耗时约 269 ms。见 `delivery-controller-final.log`。历史分页与此次新增的 XLSX 分别核实。

```sh
for browser in chromium webkit
do
  HOPAXIS_TEST_LEDGER_UI="$browser" HOPAXIS_TEST_INVENTORY_UI="$browser" \
    go test -p 2 -mod=readonly -count=1 -v ./internal/control \
    -run '^Test(CommerceInventoryBrowser|PortalLedgerBrowser)$'
done
HOPAXIS_TEST_COMMERCE_HISTORY=1 go test -p 2 -mod=readonly -count=1 -timeout=20m \
  -v ./internal/control -run '^Test(Portal|Commerce|Direct|Payment|Checkin|SharedBonus|Ticket|Merge)'
go test -p 2 -mod=readonly -count=1 -race -v ./internal/payments ./internal/commerce/xlsx ./internal/federation
go test -p 2 -mod=readonly -count=1 -race -timeout=12m -v ./internal/control \
  -run '^Test(PaymentPrivilegedCommerceRoutes|PaymentPageAuthorization|PaymentLateCouponReuse|MergeGroupedTunnelIsolation)$'
```

### 分批竞态复测

使用 `-race` 分批运行，按顶层用例名称去重。上述 107 项控制器普通用例中，106 项有通过的竞态记录。10 万条历史的 `TestCommerceFinalHistory` 使用普通构建验收。`delivery-transactions-race.log` 包含较早并行运行的两个 15 秒客户端超时，整批退出码非零。登录授权与大账单均在 `delivery-bill-race-verified.log` 中重新通过。`delivery-authority-race.log` 另覆盖支付旧单可见性、优惠释放、角色隔离和隧道映射。`delivery-label-race.log` 覆盖原套餐首改及历史摘要。上述记录没有竞态检查器告警。支付适配、XLSX 写入与第三方登录协议另有 17 项竞态用例通过，见 `delivery-protocols-race.log`。

```sh
go test -p 2 -mod=readonly -count=1 -race -timeout=45m -v ./internal/control \
  -run '^Test(Portal|Commerce|Direct|Payment|Checkin|SharedBonus|Ticket|Merge)'
```

## 验收核对表

下表区分真实本地业务、模拟外部服务和未做实机验证的条件。对应入口和配置见各编号正文。服务端文件以 `internal/control/` 为根，浏览器模块以 `internal/dashboard/assets/` 为根，支付协议位于 `internal/payments/`。测试均不需要使用真实客户或向外投递。

| 编号 | 本轮补齐的能力与关键文件 | 已通过的核对 | 边界 |
| --- | --- | --- | --- |
| C01 | `commerce_access.go`、`commerce_codes_auth.go`、`federation.go`。邮箱验证码、域名和子域、通道测试、Google 显式注册 | `TestPortalRegistrationProof`、`TestPortalGoogleExplicitSignup`。大小写与域名边界、申请冷却、限次、过期、重发、投递失败、并发只有一次创建。临时 SMTP 的 STARTTLS 注册见 `commerce-live-usage.log` | IdP 以本机签名替身验证。没有向公开邮箱投递或使用真实 Google 账号 |
| C02 | `commerce_challenge.go`、`portal-auth.js`。图片或 Cap、不同用途、登录失败阈值、刷新与键盘反馈 | `TestPortalPolicyChallenges`、`TestPortalCapProtocol`、`TestCommerceCapBrowser`。两种挑战的服务端拒绝和单次消费。两浏览器在 320 像素使用键盘操作隔离框架，外部消息忽略，模拟故障阻止注册，刷新后完成注册与登录。见 `cap-browser-{chromium,webkit}-fixed.log` | HTTPS 测试站点实现 Cap 事件与核验契约，不含正式 capd 计算引擎或真实无障碍读屏设备。图片仍需视觉辨认 |
| C03 | `commerce_codes_auth.go`、`portal-auth.js`。已验证邮箱、Telegram 恢复及邮箱变更 | `TestPortalRecoveryAndVerifiedEmail`。未验证旧邮箱、解绑、重新绑定、账号冻结、旧密码与会话失效、一次消费、保留第二因素 | 私聊使用受控投递替身。生产需要绑定及启用的通道 |
| C04 | `commerce_http.go`、`commerce_assist.go`。同事务创建会话、启用时显式全体退出、机器人两端核实同意 | `TestPortalConcurrentTakeover`、`TestPortalSingleSessionAndBot`、`TestPortalBotConsentRechecked`、`TestChatLoginConsentExpirationAndMFA`。双浏览器、已有 Cookie、旧链接、授权变化及二次验证，见 `portal-bot-consent-fixed.log` 和 `portal-takeover-race.log` | 客户页面与实时视图采用逐次授权的短请求。Node 的 SSE 使用独立 mTLS 身份，不持有客户登录权 |
| C05 | `commerce_assist.go`、`commerce_support.go`、`commerce-next.js`。只读与逐项代操作、独立凭据、倒计时、退出 | `TestPortalTemporarySupport`、`TestCommerceAccessBrowser`、`TestPaymentPrivilegedCommerceRoutes`。发起会话、重复进入、过期、客户登录隔离、禁止支付与认证、代操作审计、退出及授权变化 | 支持会话仅限明确开放的业务。不能借用登录人的正常后台权限或执行批量操作 |
| C06 | `commerce_direct.go`、`commerce_provision.go`、`payments_checkout.go`、`commerce-checkout.js`。直付和余额购买、报价、库存、优惠、端口、回退和补发 | `TestDirectFixedReceiptAndRenewal`、`TestDirectSelfGrantAndLastSeat`、`TestPaymentExpiryAndCompensation`、`TestPaymentNoInventedRefund`。真实 Node 转发、同一客户续费、赠送和回收见上文。相同通知只发放一次，支付异常需人工核实 | 无真实收款。部署失败回执由受控节点测试夹具产生，成功转发与中断恢复另有 Linux 实验 |
| C07 | `payments_terms.go`、`payments-operations.js`、`pay-common.js`。人民币手续费、冻结报价、外币最小单位、扫码、桌面及移动端场景 | `TestPaymentExactCurrenciesAndReceipts` 与 `internal/payments` 全组。核对支付宝三场景、微信两场景、易支付两场景、PayPal、Stripe、USDT。英文实付预览零折扣显示 ¥0.00，浏览器回跳不发货 | 输出来自受控协议与签名，未接官方商户沙盒、真机支付应用或实际扫码支付 |
| C08 | `payments_recovery.go`、`payments.go`、`payments_archive.go`。主动、手动核对、退避、限频、七天边界、关停新单后的恢复与通知 | `TestPaymentInquiryOrdering`、`TestPaymentArchiveLateAndRecovery`、`TestPaymentsAlertLimits`、`TestCommerceInquiryBrowser`。查单与回调两种顺序、并发、重复、错商户、错金额及人工恢复。`delivery-protocols-race.log` 单独运行 14 个支付协议与配置用例 | 四种主动查单通道需商户授权。Stripe 与 GMPay 沿用签名回调。通知不外发 |
| C09 | `payments_archive.go`、`payments-operations.js`。归档预览、释放、回执、恢复显示 | `TestPaymentArchiveRacingCallback`、`TestPaymentSandboxAndCancellation`、`TestPaymentLateCouponReuse`、`TestCommercePaymentBrowser`。归档与到账竞争，迟到实收恢复，实收和处理中订单受保护 | 仅本地处理。外部平台关单和退款需另行办理 |
| C10 | `commerce_vouchers.go`、`commerce-vouchers.js`。三类码、随机或自定义、时窗、次数、批次、筛选及撤销 | `TestCommerceVoucherBatch`、`TestCommerceVoucherConcurrentUseAndCompensation`、`TestCommerceVoucherGatesAndCredit`。500 码真实浏览器下载、重复导入拒绝、同码并发、库存与失败补偿 | 明文仅在首次成功生成时交付。历史记录无法恢复明文 |
| C11 | `commerce_sales.go`、`commerce-plan-sync.js`。上架与展示、新购、定向、过期、赠送及兑换自续独立策略 | `TestCommercePlanStoppedSale`、`TestCommercePlanSelfRightsAndReconnect`、`TestCommercePlanLegacyLabel`。出售、停售、新客伪造、老客手动及自动续期、取消、并发、保留原端口 | 自动续期的截止时间使用受控时钟。停用应用和下架均不会凭空生成新授权 |
| C12 | `commerce_plan_edit.go`、`commerce_plan_sync.go`。影响预览、版本化保存、逐户下发、进度、重试和补偿 | `TestCommercePlanFutureAndSync`、`TestCommercePlanFailureRecovery`、`TestCommercePlanVersionlessSafety`、`scripts/test_commerce_plan_live.py`。旧权益、单户失败、双入口离线、控制器中断、重连和补偿，旧费用、期限及流量保留 | 真实两台 Node 为同一隔离环境的独立 Linux 进程，不代表广域网或两台实体机 |
| C13 | `commerce_description.go`、`commerce-description.js`、`description-tree.js`。模板、三种格式、文件、预览和商店 | `TestCommerceDescription`、`TestCommercePlanBrowser`、`TestCommerceEnglishBrowser`。中英文、超长内容、无说明、危险标签、表格与安全链接、手机渲染 | Markdown 与 HTML 只接受过滤器支持的子集。自定义文案不改变实际权益 |
| C14 | `commerce_bonus.go`、`commerce-checkin.js`、`internal/spec/bonus.go` 与节点计量。权重、自然月、按期失效和批次核销 | `TestCommercePolicyBrowser`、`TestCommerceWeightedBoundary`、`TestCommerceWeightedConcurrentPlans`、`TestCommerceWeightedSelf`、`TestSharedBonusSegments`。同日并发、零权重、续期、离线、重启、旧节点和真实 TCP/UDP 扣减 | 日期边界模拟，不修改系统时钟。共享池未确认的赠量保守留存，需要收到入口确认后再分配 |
| C15 | `commerce_commission*.go`、`commerce_payout.go`、`commerce-commissions.js`。邀请码、独立账户、比例、首单或持续、确认期、提现、转余额、冲正 | `TestCommerceCommissionFreezeAndFirst`、`TestCommerceCommissionPayoutAndDebt`、`TestCommerceCommissionInvitationsAndReject` 和双浏览器回执。个人零佣、负佣后续抵扣、重复审批、人工凭证、驳回 | 付款及退款为人工流程。临时密钥和凭据不代表真实打款 |
| C16 | `commerce_statement*.go`、`internal/commerce/xlsx/`、`commerce-statements.js`。角色隔离、多维筛选、完整 XLSX 与一次性下载 | `TestCommerceStatementAmounts`、`TestCommerceStatementPermissions`、`TestCommerceStatementLarge`、`TestCommerceStatementWALSnapshot`、`TestMergeReceiptBook`。五万行、空结果、公式注入、英文表头、余额与多币种实收、跨会话及过期拒绝 | 用独立 ZIP 和 XML 阅读器核对，未在桌面版 Excel 手工打开 |
| C17 | `ticket_resources.go`、`ticket_notifications.go`、`tickets.js`。本人安全引用、脱敏自测、总开关、双通道偏好和重试 | `TestTicketOnlyOwnedReferences`、`TestTicketDiagnosisAndGroups`、`TestCommercePolicyBrowser`、`TestTicketPrivateNotifications`、`TestTicketToolsIsolation`。覆盖撤权、内部备注、已读、附件、草稿、提交、回复及公开状态。B05 实际四节点资料见本节 | 通知只发脱敏事件和短编号。使用临时绑定与 HTTP 替身，未给真实 Telegram 或 Discord 用户发消息 |
