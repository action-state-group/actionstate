// A synthetic core for fixedbytes_test.go: not the live receipt_core.js.
(function (root) {
  var KIND = "unilateral"; // @generated KIND
  var MANIFEST = {"zz_unknown_member": {"z": 1, "a": [9007199254740993, -9007199254740993, 18446744073709551617, 123456789012345678901234567890, 2.50, 1e400, -0, -0.0, 1E+2, 0.1000, 5e-400]}, "id": "example.fixedbytes.unilateral/v0", "spec_version": "aac.presentation-manifest/v0", "text": "q\" b\\ s/ \b\f\n\r\t \u0000 \u0001 \u001f  A é 🦭 é 中 🦭 𝄞      <a href=\"x\">&amp;</a> </script>", "lone_surrogate": "�", "empty": {"object": {}, "array": [], "string": ""}, "priority": 1.0, "executable": {"carrier": "module-slot", "script_sha256": "0000000000000000000000000000000000000000000000000000000000000000", "style_sha256": ["4f86e170ed4b316023096f13dfaa78d91fe45ff6d36c3adf8b1747eb7b76204c", "5c62a82015c872470fb0f1fcfcdc95ad2ad7f37b77000862503addd185dd4b1a", "f09998751c53ca2baf3c59faa48d77c0839414092321dea17bb40975c2bc2df3"]}}; // @generated MANIFEST
  var WORDS = {"z.last_first": "q\" b\\ s/ \b\f\n\r\t \u0000 \u0001 \u001f  A é 🦭 é 中 🦭 𝄞      <a href=\"x\">&amp;</a> </script>", "record.rung.two": "rung two é 🦭", "a.first_last": "a", "receipt_page.title": "page title", "rung.book_witness.line": "witness", "deal.proof.check": "proof <&>", "deal.stamp.countersigned.filled_copy": "filled", "deal.stamp.countersigned.partial_copy": "partial", "deal.stamp.countersigned.other": "not on the page", "record.rung.one": "rung one", "": "empty key", "key \u0001 \" é 🦭  ": "odd key", "shared.z": "q\" b\\ s/ \b\f\n\r\t \u0000 \u0001 \u001f  A é 🦭 é 中 🦭 𝄞      <a href=\"x\">&amp;</a> </script>", "shared.a": "A 🦭"}; // @generated WORDS
  var PACK = {"id": "example.fixedbytes.wording/v0", "sha256": "0927e9f33a5cbfc66a752285ebde43cee7c3780fb0731468dd73f733590fa780"}; // @generated PACK
  var SHARED_PACK = {"id": "example.fixedbytes.shared/v0", "sha256": "ce4acee9f431146caf350370dbf8db651075d51e700d0971ba4889e595c1cc5d"}; // @generated SHARED_PACK
  var ORDER = {"layers": ["verdict", "facts"], "trust": {"z": 2.50, "a": [[9007199254740993, -9007199254740993, 18446744073709551617, 123456789012345678901234567890, 2.50, 1e400, -0, -0.0, 1E+2, 0.1000, 5e-400]], "unknown": {"é": false}}, "technical": ["t2", "t1"]}; // @generated ORDER
  var SKELETON = {"attribute": "data-block", "unknown_member": {"big": [9007199254740993, -9007199254740993, 18446744073709551617, 123456789012345678901234567890, 2.50, 1e400, -0, -0.0, 1E+2, 0.1000, 5e-400]}, "blocks": ["verdict", "中 🦭", {}, [], true, false, null]}; // @generated SKELETON
  var KIT_CSS = ".kit::after { content: \"é 🦭   \\2028 \\\"q\\\" </style>\"; }\n\t\f\u0001\u001f\r\n"; // @generated KIT_CSS
  var KIT_DARK_CSS = "[data-receipt-module] { --x: light-dark(#fff, #000); }\n"; // @generated KIT_DARK_CSS
  var RECEIPT_CSS = "[data-receipt-module] .x { content: \"\\\\\"; }\n"; // @generated RECEIPT_CSS
  var SELLER_KIND = "x-deal-seller/v0"; // @generated SELLER_KIND
  // @inline amount-format begin
  function grouped(n /*: string */) /*: string */ {
    return n + " $1 $& é ";
  }
  function amountText(a /*: number | null */) {} function comparedAmountTexts() {} function bandFloorText() {}
  // @inline amount-format end
  var SEAL = {"moods": {"z": {"front": [["path", {"d": "M76 76", "é": "🦭 "}]], "behind": []}}, "back": [["ellipse", {"cy": "113", "cx": "60"}]], "unknown_member": [9007199254740993, -9007199254740993, 18446744073709551617, 123456789012345678901234567890, 2.50, 1e400, -0, -0.0, 1E+2, 0.1000, 5e-400], "head": [], "whiskers": [], "ball": {}}; // @generated SEAL
  root.CapsuleViewerReceipt = { kind: KIND, note: "é $1 ${x} 🦭" };
})(typeof globalThis !== "undefined" ? globalThis : this);
