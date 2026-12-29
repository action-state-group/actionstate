- A delivery row may state `line`, `quantity` with `unit`, and `destination_class` with
  `destination_ref`, so an order delivered in parts can be written (x-deal-v1). `deal offer` refuses
  a delivery row that states one of them in the wrong shape (#3808).
