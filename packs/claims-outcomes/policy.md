# Claims decision rules (fictitious)

Invented rules for the example claims dataset. No real insurer.

- No claim is approved on an inactive (lapsed) policy.
- A claim on an active policy, for a peril the policy does not exclude and an amount above the deductible, is not
  denied, unless it repeats an earlier claim.
- An approved payout is at most the policy's coverage limit less its deductible, as a decimal amount with two places.
- A claim for a peril the policy excludes is denied, and the decision names that exclusion, unless it is denied
  because the policy is inactive.
- Every amount is a decimal string with two places, rounded half up to cents, never a floating-point number.
