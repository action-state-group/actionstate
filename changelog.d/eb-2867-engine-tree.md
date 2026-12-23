- tau2-live's install block takes capsule-engine from the resolved release's own asset, checked against its
  `SHA256SUMS`, and no longer builds the retired capsule-engine repository; CI's Goose and Python jobs build
  `engine/go` of the checkout (#2867).
