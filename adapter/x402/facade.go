// SPDX-License-Identifier: Apache-2.0

// Package x402 re-exports capsule-evidence's go/store/adapter/x402,
// where the adapter is maintained.
package x402

import (
	"github.com/action-state-group/capsule-evidence/go/store/adapter"
	storex402 "github.com/action-state-group/capsule-evidence/go/store/adapter/x402"
)

// Types of storex402.
type (
	Adapter    = storex402.Adapter
	Lookup     = storex402.Lookup
	RPCBlock   = storex402.RPCBlock
	RPCLog     = storex402.RPCLog
	RPCReceipt = storex402.RPCReceipt
)

// Constants of storex402.
const (
	KeyAssetRejected           = storex402.KeyAssetRejected
	KeyPayer                   = storex402.KeyPayer
	KeyPayerRejected           = storex402.KeyPayerRejected
	KeyReceiptSigner           = storex402.KeyReceiptSigner
	MethodAuthTerms            = storex402.MethodAuthTerms
	MethodAuthWindow           = storex402.MethodAuthWindow
	MethodDeliveryBinding      = storex402.MethodDeliveryBinding
	MethodLegAmount            = storex402.MethodLegAmount
	MethodLegNetwork           = storex402.MethodLegNetwork
	MethodPayerSignature       = storex402.MethodPayerSignature
	MethodPayloadForm          = storex402.MethodPayloadForm
	MethodReceiptAuth          = storex402.MethodReceiptAuth
	MethodReceiptSignature     = storex402.MethodReceiptSignature
	MethodSettleForm           = storex402.MethodSettleForm
	MethodSettleJoin           = storex402.MethodSettleJoin
	MethodSettleOnchain        = storex402.MethodSettleOnchain
	MethodSettleSignature      = storex402.MethodSettleSignature
	MethodWrappedContent       = storex402.MethodWrappedContent
	PinAsset                   = storex402.PinAsset
	PinAssetName               = storex402.PinAssetName
	PinAssetTrust              = storex402.PinAssetTrust
	PinAssetVersion            = storex402.PinAssetVersion
	PinChain                   = storex402.PinChain
	PinPayerAccounts           = storex402.PinPayerAccounts
	PinPayerTrust              = storex402.PinPayerTrust
	PinReceiptSignerAuthorized = storex402.PinReceiptSignerAuthorized
	PropLegAmount              = storex402.PropLegAmount
	PropLegNetwork             = storex402.PropLegNetwork
	PropWrappedContent         = storex402.PropWrappedContent
	RecordedCodeLookup         = storex402.RecordedCodeLookup
	RecordedLookup             = storex402.RecordedLookup
	RecordedTxLookup           = storex402.RecordedTxLookup
	RowAssetTrust              = storex402.RowAssetTrust
	RowAuthorizationTerms      = storex402.RowAuthorizationTerms
	RowAuthorizationWindow     = storex402.RowAuthorizationWindow
	RowDeliveryBinding         = storex402.RowDeliveryBinding
	RowPayerSignature          = storex402.RowPayerSignature
	RowPayerTrust              = storex402.RowPayerTrust
	RowPayloadForm             = storex402.RowPayloadForm
	RowReceiptSignature        = storex402.RowReceiptSignature
	RowReceiptSignerAuthorized = storex402.RowReceiptSignerAuthorized
	RowSettleResponseForm      = storex402.RowSettleResponseForm
	RowSettleResponseJoin      = storex402.RowSettleResponseJoin
	RowSettleResponseSignature = storex402.RowSettleResponseSignature
	RowSettlementOnchain       = storex402.RowSettlementOnchain
)

// CheckObjects is storex402.CheckObjects.
func CheckObjects(payload []byte, response []byte, receipt []byte, policy adapter.TrustPolicy) []adapter.PropertyResult {
	return storex402.CheckObjects(payload, response, receipt, policy)
}
