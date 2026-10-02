// Package contracts contains the explicit Go DTOs used by the typed graph example.
package contracts

type StartOrderInput struct {
	OrderID          string  `json:"orderId"`
	Amount           float64 `json:"amount"`
	PaymentMode      string  `json:"paymentMode,omitempty"`
	SimulateIncident bool    `json:"simulateIncident,omitempty"`
}

type OrderInput struct {
	OrderID          string  `json:"orderId,omitempty"`
	Amount           float64 `json:"amount,omitempty"`
	PaymentMode      string  `json:"paymentMode,omitempty"`
	SimulateIncident bool    `json:"simulateIncident,omitempty"`
}

type (
	ValidationOutput struct {
		Validated bool `json:"validated"`
	}
	InventoryOutput struct {
		InventoryReserved bool `json:"inventoryReserved"`
	}
	PaymentOutput struct {
		PaymentCharged bool `json:"paymentCharged"`
	}
	DispatchOutput struct {
		Dispatched bool `json:"dispatched"`
	}
	CancellationOutput struct {
		CancellationNotified bool `json:"cancellationNotified"`
	}
	DispatchApproval struct {
		Approved bool `json:"approved"`
	}
)
