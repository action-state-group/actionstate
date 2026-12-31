- Before the first seller's email is filed, the person is asked whether its
  sender's domain may be looked up on the internet. `deal note --email` prints
  the question and files nothing until `deal email-lookup --allow yes` keeps
  their yes. After a no neither it nor `deal tick` looks anything up, and a
  profile that was never asked counts as a no for the tick. A yes covers only
  the lookup services the question named.
