# Let customers create routes after purchase

Create a self-service entitlement plan if customers should enter a destination IP and port themselves. A successful order grants access automatically. A fixed-route plan delivers a predetermined route instead.

## Configure a public plan

1. Enable the customer and plans app. Prepare an entry template and a shared pool of free ports. Enable entry metering for data allowances.
2. Open plans under **Customers and billing**. Create a plan with the self-service wizard. Pick templates and customer-facing labels.
3. For example, offer ports `20000–20999` with random allocation, allow five rules and restrict destinations to approved application addresses on ports `443,8443`. Review the destination policy separately before allowing domains.
4. Set price, period, stock and bandwidth. Enable public sale, storefront visibility and new purchases. Check the preview and publish.

## Create a rule as a customer

Sign in at `/portal` and buy the plan. When the order completes, open self-service forwarding and choose a subscription, protocol and template. Enter the destination address and port.

![New forwarding rule in the Classic portal with a shared entry port pool and automatic allocation](../../docs/images/self-service-en.png)

The preview shows the proposed port and expected public port. Drawing a new random port invalidates the previous preview. Confirm the selection, wait for the Node acknowledgement and copy the published endpoint.

## If creation is unavailable

Check the subscription and account expiry dates, port and rule caps, common port availability and permitted destination range. When several grants exist, select the one you want to use. See [self-service](../../docs/selfservice.md), [stock policies](../../docs/inventory.md) and [personal statements](../../docs/portal-ledger.md).
