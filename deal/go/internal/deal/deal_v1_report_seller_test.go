// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"reflect"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
)

func TestSellerRowNotesNameTheBuyer(t *testing.T) {
	rows := []xdealv1.ReportRow{{ID: "delivered", Status: rowstatus.Waiting, Check: xdealv1.CheckPassed}}
	notes := v1RowStateNotes(map[string][]string{"delivered": {"first"}}, rows, false, nil, nil)
	if want := []string{"first", shopSignedNothingNote}; !reflect.DeepEqual(notes["delivered"], want) {
		t.Fatalf("buyer's notes = %q, want %q", notes["delivered"], want)
	}
	sellerRowNotes(notes)
	if want := []string{"first", buyerSignedNothingNote}; !reflect.DeepEqual(notes["delivered"], want) {
		t.Fatalf("seller's notes = %q, want %q", notes["delivered"], want)
	}
	sellerRowNotes(nil)
}

func TestAgreementRole(t *testing.T) {
	for in, want := range map[string]string{
		`{"payload":{"body":{"role":"seller"}}}`: xdealv1.RoleSeller,
		`{"payload":{"body":{"role":"buyer"}}}`:  xdealv1.RoleBuyer,
		`{}`:                                     "",
		``:                                       "",
	} {
		if got := agreementRole([]byte(in)); got != want {
			t.Errorf("agreementRole(%q) = %q, want %q", in, got, want)
		}
	}
}
