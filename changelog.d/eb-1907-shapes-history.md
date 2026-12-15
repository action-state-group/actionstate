### Changed (vectors): a shape for a Mesh key minted for `inference-service-history/3`

The disclosure pack vectors (`testdata/disclosure-pack/`) add the shape "mesh plugin sharing Service History, /3 key", which reads `service_history/5` and `/6` into `identified` (a key serves one revision, so the earlier `/1` shape's `/3` and `/4` do not apply to it), and add those two definitions to `known_definitions`. The two Service History shapes carry `service_history_served`, the definitions the book's key serves, beside `policy` and `reads`. The earlier member and its digest are unchanged (#1907).
