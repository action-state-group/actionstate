- ARD demo: `examples/ard/seller-kit/` runs the two demo sellers on another organisation's own host and domain (Docker
  Compose with a TLS proxy, one page of what the host must expose, and the DNS records to publish). Disputes across the two
  domains are not in it yet (evidencebook#1744).

The README says both sides must be online for a purchase or a dispute to finish.
