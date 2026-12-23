- Hosted demo seller (`examples/ard/hosted`): the book is saved to the bucket between cutting a checkpoint and sending it to
  the witness, so an instance that dies cannot leave the saved book behind the witness, which refused every later
  checkpoint (evidencebook#1765). Takes effect at the next hosted deploy.
