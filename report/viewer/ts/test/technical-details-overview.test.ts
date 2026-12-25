// SPDX-License-Identifier: BSD-3-Clause
import { describe, expect, it } from "vitest";
import { commandForOpenedFile } from "../src/for-checkers.js";

const file = (name: string) => ({
  protocol: "file:",
  pathname: `/home/r/${name}`,
});

describe("the re-check command names the file the reader has open (actionstate#3331)", () => {
  const written = "capsulectl deal verify --bundle p1-receipt.html";

  it("follows a renamed or copied page", () => {
    expect(commandForOpenedFile(written, file("copy.html"))).toBe(
      "capsulectl deal verify --bundle copy.html",
    );
    expect(commandForOpenedFile(written, file("my%20receipt%20(2).html"))).toBe(
      "capsulectl deal verify --bundle 'my receipt (2).html'",
    );
    expect(commandForOpenedFile(written, file("o'brien.html"))).toBe(
      "capsulectl deal verify --bundle 'o'\\''brien.html'",
    );
  });

  it("replaces a quoted written name and keeps what follows it", () => {
    expect(
      commandForOpenedFile(
        "capsulectl deal verify --bundle 'a b.html' --witness-directory d",
        file("c.html"),
      ),
    ).toBe("capsulectl deal verify --bundle c.html --witness-directory d");
  });

  it("leaves another file's command, a served page and no location as written", () => {
    const proof = "capsulectl deal verify --bundle deal.bundle.json";
    expect(commandForOpenedFile(proof, file("c.html"))).toBe(proof);
    expect(
      commandForOpenedFile(written, {
        protocol: "https:",
        pathname: "/x/c.html",
      }),
    ).toBe(written);
    expect(commandForOpenedFile(written, undefined)).toBe(written);
    expect(commandForOpenedFile(written, file("c%ZZ.html"))).toBe(written);
  });
});
