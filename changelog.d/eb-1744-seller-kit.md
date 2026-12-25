- ARD demo: `examples/ard/seller-kit/` runs the two demo sellers on another organisation's own host and domain (Docker
  Compose with a TLS proxy, one page of what the host must expose, and the DNS records to publish).

The README says both sides must be online for a purchase or a dispute to finish.
The seller kit README gives the DNS record and the Caddy configuration for the buyer's adjudicator.
