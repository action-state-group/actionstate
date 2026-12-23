- `deal report` on an x-deal-v1 deal: your own report and `--bundle` carry `held_orders`, one entry per
  paused check with every reason, the failing limits' figures, what the order came to and your answer with the
  label the host showed (#2107). A copy for someone else, and `--withheld`, carry none of it. The member
  is not signed: it says what your own software recorded. A settlement report refuses to carry a receipt bundle that holds them. `--bundle`'s help says so.
