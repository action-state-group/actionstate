- Recovery eval (#2428, #2475): the baseline covers nine products. The Buzz agent plugin (not built, #2161) and Muse
  (private source, no read credential) are listed as `excluded` in `test/recovery-eval/products.json` with their reasons,
  and `recovery_seeds.py compare` now refuses a candidate that did not score every seed.
