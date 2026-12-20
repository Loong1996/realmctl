# 接入样例

文件取自[NodeInject 4.0 接入说明](../../docs/xboard-integration.md)。仅作本地开发参考，全部地址和 ID 为示例。适用版本为 realmctl v0.4.0。接入时请先查询 `capabilities`。

- [混合授权](grants-mixed.json)由管理端所有者在可信环境签发。前置分组 `fronts` 允许直接管理，IX 要求独立审批。替换所有设备 ID 和业务地址。该文件不包含密钥。
- [双跳批量意图](two-entrances.json)由应用后端调用 `POST /api/v1/changes/preview`。展示变更，按 `can_execute`、`can_submit` 和 `requires_approval` 选择下一步。不得跳过审批、签名校验或原回执核对。
- [只读授权中的一行](grant-readonly-row.json)需按实际线路逐跳配置，所有行组成数组交给所有者。浏览器不得持有任何应用凭据。

[SDK 入口](../README.md) · [OpenAPI](../../internal/web/openapi.yaml) · [验证范围](../../docs/verification-paths.md)
