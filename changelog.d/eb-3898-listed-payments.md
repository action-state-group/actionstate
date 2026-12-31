### Added: a deal says which of two equal payments it is making, and makes no third

- When the agreed offer lists the same payment twice (a deposit of $40 and a balance of $40), the payment card says "Payment 1 of 2, $40. $40 is left after this." and then "Balance, $40. This is the last payment.", or that an earlier one was started and its result is not known. A payment that matches no unpaid one in the offer is stopped, and no yes goes past it; `deal settle --sent` counts again. (#3898)
- The rules checker of such a payment is given the agreed offer, so the Everyday Rules 0.4.1 ask for each listed payment, the first included. (#3898)
