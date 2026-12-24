- **Report pages name where to fetch a case they leave out.** `capsulectl book report build --fetch-endpoint <https origin>`
  (and `judge/run_case_set.py --fetch-endpoint`) puts the `book report fetch` command in the case-set notice; without it,
  a page that leaves cases out says it names no endpoint for fetching them (evidencebook#2486, #2125).
