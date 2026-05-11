import { useState } from "react";

import type { Modal } from "./types";

export function useRequestSelection() {
  const [modal, setModal] = useState<Modal>(null);
  const [detailRequestId, setDetailRequestId] = useState("");
  const [selectedBlockId, setSelectedBlockId] = useState("");

  function openRequestDetails(requestId: string) {
    setDetailRequestId(requestId);
    setModal("request-details");
  }

  function closeRequestDetails() {
    setModal(null);
    setDetailRequestId("");
  }

  function openBlockDetails(blockId: string) {
    setSelectedBlockId(blockId);
    setModal("block");
  }

  function openCreateRequest() {
    setModal("create-request");
  }

  function closeModal() {
    setModal(null);
  }

  return {
    modal,
    detailRequestId,
    selectedBlockId,
    closeModal,
    closeRequestDetails,
    openBlockDetails,
    openCreateRequest,
    openRequestDetails,
  };
}
