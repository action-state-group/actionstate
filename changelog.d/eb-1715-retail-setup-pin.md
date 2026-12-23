### Fixed: the setup page for the retail rules pins a check that can pass a payment (#1715)

- `skills/deal/references/setup.md` gives three commands that pin the check run before each payment, with the person's key as its approver, and says to run them again after an upgrade. Before, it pointed to a general page: a pin made from that let the person approve the rules and then refused every payment.
