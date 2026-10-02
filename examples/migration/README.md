# Imported order process

Run `nix develop`, `task setup`, then `task example` from the repository root.
Select **OrderFulfillment** at <http://127.0.0.1:5173>.

`order.bpmn` is the source diagram. `task generate` imports it to `order.orq.json`,
writes the element-accounting report, and generates the `gen/order` Go package.
`main.go` implements the generated interfaces and registers their exact topics
with the Go worker. No per-task HTTP server is needed.

1. Choose **Start Request** and enter `{"orderId":"order-42","amount":125}`.
2. The validator runs, then inventory reservation and payment run in parallel
   inside the fulfillment subprocess.
3. Open the request at the **approval** node and choose **Send Message**.
4. The dispatcher runs and the subprocess and request complete. Inspect the
   resulting variables and activity history.

For a modeled business failure, start with
`{"orderId":"order-43","amount":125,"paymentMode":"decline"}`. The payment
handler returns `BusinessError{Code: "PAYMENT_DECLINED"}`. Its boundary cancels
subprocess work and runs the cancellation notification. The request finishes
without dispatching the order.

An amount of zero follows the default rejection route. Setting
`"simulateIncident":true` makes validation return a technical error, demonstrating
retry/incident handling. An order left at approval for five minutes takes the
interrupting timeout route.

The browser test at `apps/web/e2e/migration.pw.ts` drives the console against the
real backend and this worker, records a video, and writes screenshots. See
[evidence](../../docs/evidence/README.md) for the reproducible command.
