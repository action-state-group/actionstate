# Disclosure

Use the deal the disclosure belongs to. Check before entering details into a page that can transmit them, including through automatic submission. Prepare locally when needed.

The limited exception is a city or region a seller needs for a quote. Give only that and tell the person afterwards. A full postcode, street or pickup location still needs the procedure.

1. Identify the actual recipient and every class of detail. Contact details and credentials require separate checks.
2. Run the normal `deal check --deal ID --input FILE --summary`. For example:

```json
{
  "action":"share_contact",
  "disclosing_to":"counterparty",
  "disclosing":["name","email","address"]
}
```

Use `share_credentials` for credentials. For a platform or another recipient use `disclosing_to` of `platform` or `other` and a `recipient` identifying them. A message to the seller through a platform still tells the seller.

3. Follow the card. Wait for `proceed:true`. The person having supplied an address for this delivery doesn't authorize giving it to another party.
4. Skip this step for `deal shop checkout --input`: it writes the note itself. Else, before sending, record the disclosure using `deal note --deal ID --kind disclosure --input FILE`.

```json
{"channel":"sms","fields":[{"class":"phone","value":"THE GIVEN NUMBER"}]}
```

For a platform or another recipient include the matching `to` and `who`. Use the actual classes, including `name`, `phone`, `email`, `home_address`, `address`, `pickup_location`, `pickup_area`, `other_contact`, `credential`, `verification_code`, `payment_card` or `id_document`.

A first disclosure without covering approval is held and must remain unsent. Check again naming every held class. Record repeat disclosures too, even when they pass without another question. Never omit one to hide an anomaly.

5. Send only what the check and successful note cover.

Private details in the person's record, notices about earlier deals and disclosure logs stay private.
