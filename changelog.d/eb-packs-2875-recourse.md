- The deal plugin's rules check reads how a payment is paid from what the deal
  already agreed when the pay check leaves `recourse` out or gives the rail
  alone, so a refundable order is not asked about as if nobody knew
  (actionstate#2875). A stated value wins. A refundability said of one rail is not read for
  another, by the rules or the card. An x-deal-v0 deal keeps the gap: its checker input is sealed,
  so it reads only what the check states.
