# Modeler Feature

The modeler owns the operator canvas UI: runtime polling, request selection, flow visualization, and modal-based inspection panels.

Routes should only compose this feature. Shared API access remains in `src/lib/api`, and shared UI primitives remain in `src/components/ui`.
