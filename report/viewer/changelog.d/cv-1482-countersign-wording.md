### Changed

- A countersigner that matches no record key no longer reads as another party or as independent (#1482). The evidence page says its key is not tied to any record key, whether or not a countersigner list names it, and the provider receipt's countersignature note says the same. The deal receipt's stamp for a countersignature on the file itself says the same for a listed signer, and reads "Countersigned by an unlisted key" for an unlisted one. The provider receipt's trust row is titled "Countersignature" for every kind.
