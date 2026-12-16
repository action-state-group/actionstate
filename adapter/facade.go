// SPDX-License-Identifier: Apache-2.0

// Package adapter re-exports capsule-evidence's go/store/adapter,
// where the adapter is maintained.
package adapter

import (
	storeadapter "github.com/action-state-group/capsule-evidence/go/store/adapter"
)

// Types of storeadapter.
type (
	Adapter        = storeadapter.Adapter
	Evaluation     = storeadapter.Evaluation
	NativeObject   = storeadapter.NativeObject
	Object         = storeadapter.Object
	Property       = storeadapter.Property
	PropertyResult = storeadapter.PropertyResult
	Relation       = storeadapter.Relation
	Requirement    = storeadapter.Requirement
	Status         = storeadapter.Status
	TrustPolicy    = storeadapter.TrustPolicy
)

// Constants of storeadapter.
const (
	Fail                = storeadapter.Fail
	Inconclusive        = storeadapter.Inconclusive
	IsTheCheck          = storeadapter.IsTheCheck
	NativeCheck         = storeadapter.NativeCheck
	NotChecked          = storeadapter.NotChecked
	NotPresent          = storeadapter.NotPresent
	Pass                = storeadapter.Pass
	PinPolicyID         = storeadapter.PinPolicyID
	SupportedByTheCheck = storeadapter.SupportedByTheCheck
)

// AnyFail is storeadapter.AnyFail.
func AnyFail(results []storeadapter.PropertyResult) bool {
	return storeadapter.AnyFail(results)
}

// CheckName is storeadapter.CheckName.
func CheckName(r storeadapter.PropertyResult) string {
	return storeadapter.CheckName(r)
}

// Evaluate is storeadapter.Evaluate.
func Evaluate(results []storeadapter.PropertyResult, req storeadapter.Requirement) storeadapter.Evaluation {
	return storeadapter.Evaluate(results, req)
}

// Find is storeadapter.Find.
func Find(results []storeadapter.PropertyResult, property string) (storeadapter.PropertyResult, bool) {
	return storeadapter.Find(results, property)
}

// FindCheck is storeadapter.FindCheck.
func FindCheck(results []storeadapter.PropertyResult, name string) (storeadapter.PropertyResult, bool) {
	return storeadapter.FindCheck(results, name)
}

// LoadTrustPolicy is storeadapter.LoadTrustPolicy.
func LoadTrustPolicy(path string) (storeadapter.TrustPolicy, error) {
	return storeadapter.LoadTrustPolicy(path)
}

// NativeCheckReport is storeadapter.NativeCheckReport.
func NativeCheckReport(check string, object string, status storeadapter.Status, method string, explanation string, extra map[string]string) storeadapter.PropertyResult {
	return storeadapter.NativeCheckReport(check, object, status, method, explanation, extra)
}

// NativeCheckResult is storeadapter.NativeCheckResult.
func NativeCheckResult(check string, status storeadapter.Status, method string, explanation string) storeadapter.PropertyResult {
	return storeadapter.NativeCheckResult(check, status, method, explanation)
}
