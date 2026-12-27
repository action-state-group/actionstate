// SPDX-License-Identifier: BSD-3-Clause
import { openFirstFold } from "./helpers/open-first-fold.js";
import { existsSync } from "node:fs";
import { resolve } from "node:path";
import { build } from "esbuild";
import {
  chromium,
  type Browser,
  type LaunchOptions,
  type Page,
} from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

// The banner frame check in a real browser, which computes what jsdom does
// not: pseudo-elements, and the transform and margin properties. A module
// whose stylesheet changes how the banner reads is discarded for the
// refusal (presentation contract section 6.2).

function browserPath(): string | undefined {
  return [
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = browserPath();

// Every case runs at several zoom levels and with each kind of scrollbar,
// where an honest module must still render. Headless Chrome hides scrollbars
// by default; CI pages meet classic ones, which change the width an auto
// margin resolves to, and a phone or a Mac shows overlay ones.
const CLASSIC = {
  ignoreDefaultArgs: ["--hide-scrollbars"],
  args: ["--disable-features=OverlayScrollbar,FluentOverlayScrollbar"],
};
const SETTINGS: readonly {
  name: string;
  launch: LaunchOptions;
  scale: number;
  css: string;
}[] = [
  { name: "classic scrollbars", launch: CLASSIC, scale: 1, css: "" },
  {
    name: "classic scrollbars, device scale 2",
    launch: CLASSIC,
    scale: 2,
    css: "",
  },
  {
    name: "classic scrollbars, device scale 3",
    launch: CLASSIC,
    scale: 3,
    css: "",
  },
  {
    name: "classic scrollbars, page zoom 50%",
    launch: CLASSIC,
    scale: 1,
    css: "html{zoom:.5}",
  },
  {
    name: "classic scrollbars, page zoom 200%",
    launch: CLASSIC,
    scale: 1,
    css: "html{zoom:2}",
  },
  {
    name: "overlay scrollbars",
    launch: {
      ignoreDefaultArgs: ["--hide-scrollbars"],
      args: ["--enable-features=OverlayScrollbar"],
    },
    scale: 1,
    css: "",
  },
  { name: "hidden scrollbars", launch: {}, scale: 1, css: "" },
];

for (const setting of SETTINGS)
  describe.skipIf(executablePath === undefined)(
    `a module stylesheet that changes how the banner reads, in a browser with ${setting.name}`,
    () => {
      let browser: Browser;
      let page: Page;
      let runtime: string;
      let bundle: unknown;

      beforeAll(async () => {
        browser = await launchChromium({
          executablePath: executablePath!,
          ...setting.launch,
        });
        const result = await build({
          stdin: {
            contents: [
              'export { renderEvidenceGraph } from "./src/evidence-graph-view.ts";',
              'export { PresentationRegistry } from "./src/presentation-registry.ts";',
            ].join("\n"),
            resolveDir: process.cwd(),
            loader: "ts",
          },
          bundle: true,
          format: "iife",
          globalName: "Frame",
          write: false,
        });
        runtime = result.outputFiles[0]!.text;
        // Nothing is signed, so the page has a details line to protect.
        bundle = (
          await sealEvidenceBundle({
            root: "deal",
            records: [{ capsule_id: "deal" }],
            disclosures: { deal: { agent_input: { step: "open" } } },
          })
        ).bundle;
        page = await browser.newPage({ deviceScaleFactor: setting.scale });
        await page.addInitScript(openFirstFold);
      });

      afterAll(async () => {
        await browser?.close();
      });

      // Renders the bundle with a module that draws a marker and adds `css`
      // to its region; reports whether the module's content was kept.
      // `scroll` scrolls the element it selects to its first offset before the
      // frame is drawn and to its second while the module renders, as a reader
      // might. `csp` is a page style policy, and `markerStyle` the marker's
      // own style, set through the CSSOM, which no style policy blocks.
      // `chrome` has the module ask for the compliance card's chrome, and
      // `transient` removes `css` on the next frame.
      async function kept(
        css: string,
        pageCss = "",
        scroll?: readonly [string, number, number],
        {
          csp,
          markerStyle,
          late,
          hostScript,
          chrome,
          transient,
          embeds,
        }: {
          csp?: string;
          markerStyle?: string;
          late?: { css: string; when: "timer" | "frame" };
          hostScript?: string;
          chrome?: boolean;
          transient?: boolean;
          embeds?: "format" | "receipt";
        } = {},
      ): Promise<boolean> {
        // A fresh document each time: setContent reuses the document, and a
        // policy set in a meta tag would stay with it.
        await page.goto("about:blank");
        // The shell's rule that centres the page with auto margins.
        await page.setContent(
          "<!doctype html><html><head>" +
            (csp === undefined
              ? ""
              : `<meta http-equiv="Content-Security-Policy" content="${csp}">`) +
            "<style>" +
            "body{margin:0}#app{max-width:600px;margin-inline:auto}" +
            setting.css +
            pageCss +
            '</style></head><body><div id="host"></div></body></html>',
        );
        if (hostScript !== undefined)
          await page.addScriptTag({ content: hostScript });
        await page.addScriptTag({ content: runtime });
        const result = await page.evaluate(
          async ({
            bundle,
            css,
            scroll,
            markerStyle,
            late,
            chrome,
            transient,
            embeds,
          }) => {
            const { renderEvidenceGraph, PresentationRegistry } = (
              globalThis as unknown as {
                Frame: {
                  renderEvidenceGraph: (
                    bundle: unknown,
                    root: HTMLElement,
                    countersigners: undefined,
                    options: { registry: unknown },
                  ) => Promise<void>;
                  PresentationRegistry: new () => {
                    register(module: unknown): void;
                  };
                };
              }
            ).Frame;
            const registry = new PresentationRegistry();
            registry.register({
              manifest: {
                spec_version: "aac.presentation-manifest/v0",
                id: "org.example.banner-test/v0",
                presentation_api: "aac.presentation-api/v0",
                runtime_min: "0.1.0",
                trust_class: "trusted-executable",
                requires: { bundle_kind: "evidence-bundle/v2" },
                audiences: ["*"],
                formats: ["html", "fragment", "embedded"],
                fallback: false,
                priority: 1,
                executable: {
                  carrier: "module-slot",
                  script_sha256: "0".repeat(64),
                },
              },
              canRender: () => {
                if (scroll !== undefined)
                  document.querySelector(scroll[0])!.scrollTop = scroll[1];
                return true;
              },
              buildModel: () => ({}),
              render: (
                _model: unknown,
                host: { L1: HTMLElement; setChromeClass(name: string): void },
              ) => {
                // The compliance card's chrome, as the contract report asks for.
                if (chrome) host.setChromeClass("cc");
                if (scroll !== undefined)
                  document.querySelector(scroll[0])!.scrollTop = scroll[2];
                (
                  globalThis as { readerScrolls?: () => void }
                ).readerScrolls?.();
                const marker = document.createElement("p");
                marker.dataset.testModule = "";
                if (markerStyle !== undefined)
                  marker.style.cssText = markerStyle;
                host.L1.append(marker);
                const style = document.createElement("style");
                style.textContent = css;
                host.L1.append(style);
                // Gone before the check after the page settles, so only the
                // check right after render can see it.
                if (transient) requestAnimationFrame(() => style.remove());
                if (late !== undefined) {
                  const add = (): void => {
                    // Drawn while the module is still on the page, so only the
                    // check after the page settles can catch it.
                    (globalThis as { lateOnPage?: boolean }).lateOnPage =
                      marker.isConnected;
                    const later = document.createElement("style");
                    later.textContent = late.css;
                    host.L1.append(later);
                  };
                  if (late.when === "timer") setTimeout(add, 0);
                  else requestAnimationFrame(add);
                }
              },
            });
            const root = document.createElement("main");
            root.id = "app";
            document.getElementById("host")!.append(root);
            if (embeds === "receipt")
              root.setAttribute("data-receipt-carrier", "report");
            await renderEvidenceGraph(bundle, root, undefined, {
              registry,
              ...(embeds === "format" ? { format: "embedded" } : {}),
            });
            return root.querySelector("[data-test-module]") !== null;
          },
          { bundle, css, scroll, markerStyle, late, chrome, transient, embeds },
        );
        if (
          late !== undefined &&
          (await page.evaluate(
            () => (globalThis as { lateOnPage?: boolean }).lateOnPage,
          )) !== true
        )
          throw new Error(
            "the late stylesheet was not drawn beside the module",
          );
        return result;
      }

      it("one that styles only its own content renders", async () => {
        expect(await kept("[data-test-module]{color:red;margin-top:4px}")).toBe(
          true,
        );
      });

      it("one that makes the page scroll renders", async () => {
        expect(
          await kept(
            "html::-webkit-scrollbar{width:15px}[data-test-module]{height:3000px}",
          ),
        ).toBe(true);
      });

      // A ::before or ::after with no content draws no box, so a property
      // set on it shows or hides nothing: WebKit (Safari 18) reports some of
      // such a pseudo's properties as "" after a relayout at some widths,
      // which once refused the EU case-set page at 393 px (capsule-viewer#976).
      // One with content is still compared (the content cases below).
      it.each(["format", "receipt"] as const)(
        "one on a page that embeds the report leaves its scrollbar alone (%s)",
        async (embeds) => {
          await kept("", "", undefined, { embeds });
          expect(
            await page.evaluate(() => document.adoptedStyleSheets.length),
          ).toBe(0);
        },
      );

      it("one that hides the banner only once the scrollbar is given back is discarded", async () => {
        // Just under the host's width with no scrollbar, in the page's own px.
        const zoom = Number(/zoom:([\d.]+)/.exec(setting.css)?.[1] ?? 1);
        const hide =
          `@container (min-width:${1280 / zoom - 5}px)` +
          "{[data-verify]{visibility:hidden}}";
        expect(await kept(hide, "#host{container-type:inline-size}")).toBe(
          false,
        );
      });

      it("one on a host whose padding follows the window's width keeps a short page", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "#app{padding-inline:5%}",
          ),
        ).toBe(true);
      });

      it("one whose styles stop a long page scrolling and hide the banner there is discarded", async () => {
        const zoom = Number(/zoom:([\d.]+)/.exec(setting.css)?.[1] ?? 1);
        expect(
          await kept(
            "body #host::after{height:0}" +
              `@container (min-width:${1280 / zoom - 5}px)` +
              "{[data-verify]{visibility:hidden}}",
            "#host{container-type:inline-size}" +
              "#host::after{content:'';display:block;height:3000px}",
          ),
        ).toBe(false);
      });

      // A reader's window where the banner's text wraps: a scrollbar the
      // module's content brings in would wrap it again (actionstate#3785).
      it.each([
        [390, 844],
        [756, 469],
        [800, 600],
        [1280, 720],
      ])(
        "one that makes a %ix%i page start to scroll renders, and one that also restyles the banner does not",
        async (width, height) => {
          await page.setViewportSize({ width, height });
          try {
            // The banner spans the window and its bar pushes a link to the
            // far side with an auto margin, as a rule report's chrome does:
            // any width the page loses changes that margin.
            const full = "#app{max-width:none}";
            const host =
              "[data-verify]{display:block;margin-left:auto;width:8em}";
            const tall = "[data-test-module]{height:3000px}";
            expect(await kept(tall, full + host)).toBe(true);
            expect(
              await kept(
                `${tall}[data-verify]{visibility:hidden}`,
                full + host,
              ),
            ).toBe(false);
            // Given back after the last check.
            expect(
              await page.evaluate(() => [
                document.documentElement.getAttribute("style"),
                document.adoptedStyleSheets.length,
              ]),
            ).toEqual([null, 0]);
          } finally {
            await page.setViewportSize({ width: 1280, height: 720 });
          }
        },
      );

      it("one that styles a ::before or ::after that has no content renders", async () => {
        expect(
          await kept(
            "[data-verify]::before,.cv-shell-bar::after,#app::before{opacity:0.5;transform:scale(2);color:#fff}",
          ),
        ).toBe(true);
      });

      it("one that makes the page scroll renders where the margin drops to zero", async () => {
        // 10px of room: 5px margins, and none once a 15px scrollbar appears.
        expect(
          await kept(
            "html::-webkit-scrollbar{width:15px}[data-test-module]{height:3000px}",
            "#app{max-width:1270px}",
          ),
        ).toBe(true);
      });

      // An embedded host that places its widget with percentages, whose used px
      // move when the page grows a scrollbar.
      for (const host of [
        "#host{position:absolute;left:50%;transform:translateX(-50%);width:80%}",
        "#host{transform:translateX(-50%);margin-left:50%;width:80%}",
        "body{margin:2%}",
      ])
        it(`one that makes the page scroll renders on a host with ${host}`, async () => {
          expect(
            await kept(
              "html::-webkit-scrollbar{width:15px}[data-test-module]{height:3000px}",
              host,
            ),
          ).toBe(true);
        });

      it("one that moves a positioned host by its bottom offset is discarded", async () => {
        expect(
          await kept(
            "#host{bottom:100vh}",
            "#host{position:absolute;left:50%;transform:translateX(-50%);width:80%}",
          ),
        ).toBe(false);
      });

      it("one that moves a flex-centred host by its bottom margin is discarded", async () => {
        expect(
          await kept(
            "#host{margin-bottom:200vh}",
            "body{display:flex;align-items:center;height:100vh}#host{width:600px;flex:none}",
          ),
        ).toBe(false);
      });

      it("one that shifts each positioned ancestor within the slack is discarded", async () => {
        expect(
          await kept(
            "html,body,#host{top:-9px;margin-top:-9px}",
            "html,body,#host{position:relative}",
          ),
        ).toBe(false);
      });

      // At page zoom 200% a classic scrollbar is 30 viewport px, and a host
      // that floats the widget right moves it by all of it, past the sideways
      // bound; the honest module is discarded, which fails closed (#116).
      it.skipIf(setting.css === "html{zoom:2}")(
        "one that makes the page scroll renders on a host that floats it right",
        async () => {
          expect(
            await kept(
              "html::-webkit-scrollbar{width:15px}[data-test-module]{height:3000px}",
              "#host{float:right;width:500px}",
            ),
          ).toBe(true);
        },
      );

      it("one renders while a reader scrolls a scaled host", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "#host{transform:scale(.5);transform-origin:0 0;height:50px;overflow:auto}#host::after{content:'';display:block;height:1000px}",
            ["#host", 100, 0],
          ),
        ).toBe(true);
      });

      it("one renders while a reader scrolls the page", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "html{transform:scale(.5);transform-origin:0 0}body{padding-bottom:3000px}",
            ["html", 0, 100],
          ),
        ).toBe(true);
      });

      it("one renders on a flex-centred host", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "body{display:flex;align-items:center;height:100vh}#host{width:600px;flex:none}",
          ),
        ).toBe(true);
      });

      it("one renders on a host that already styles the root's ancestors", async () => {
        // Compared before and after the module renders: the host's own styles
        // are no module's doing.
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "html{transform:scale(0.5)}body{opacity:0.5;margin-top:-10px}",
          ),
        ).toBe(true);
      });

      it("one renders while a reader scrolls a rotated host", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "#host{transform:rotate(90deg);height:50px;overflow:auto}#host::after{content:'';display:block;height:1000px}",
            ["#host", 100, 0],
          ),
        ).toBe(true);
      });

      it("one renders while a reader scrolls a host of fractional height", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "#host{height:100.25px;overflow:auto}#host::after{content:'';display:block;height:30000px}",
            ["#host", 20000, 20000],
          ),
        ).toBe(true);
      });

      // At page zoom 50% the three 9px rises lift the bar by 9 viewport px in
      // all, which the place bound allows.
      it.skipIf(setting.css === "html{zoom:.5}")(
        "one that shifts each ancestor up within the slack is discarded",
        async () => {
          expect(await kept("html,body,#host{margin-top:-9px}")).toBe(false);
        },
      );

      it.skipIf(setting.css === "html{zoom:.5}")(
        "one that makes a scrolled host's height fractional and shifts each ancestor within the slack is discarded",
        async () => {
          expect(
            await kept(
              "#host{height:100.25px}html,body,#host{margin-top:-9px}",
              "#host{height:100px;overflow:auto}#host::after{content:'';display:block;height:30000px}",
              ["#host", 20000, 20000],
            ),
          ).toBe(false);
        },
      );

      it("one that covers a widget lower on a long host page where it first shows is discarded", async () => {
        expect(
          await kept(
            "[data-test-module]{position:fixed;margin:0;top:0;left:0;right:0;height:340px;background:#fff}",
            "#host{margin-top:300px}body{padding-bottom:3000px}",
          ),
        ).toBe(false);
      });

      it("one renders on a host that shows the widget below the first screen under a fixed header", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "body::before{content:'';position:fixed;top:0;left:0;right:0;height:80px;background:#fff}#host{margin-top:2000px}body{padding-bottom:3000px}",
          ),
        ).toBe(true);
      });

      it("one that draws a layer over the banner under a page style policy is discarded", async () => {
        // The check's own stylesheet is constructed, which no policy blocks.
        const overlay =
          "position:fixed;margin:0;top:0;left:0;right:0;height:100vh;background:#eee;pointer-events:none";
        expect(
          await kept("", "", undefined, {
            csp: "style-src 'none'",
            markerStyle: overlay,
          }),
        ).toBe(false);
        expect(await kept("", "", undefined, { csp: "style-src 'none'" })).toBe(
          true,
        );
      });

      // Drawn just after render returns, as a module that opens a toolbar or a
      // modal once its data is in might.
      for (const when of ["timer", "frame"] as const) {
        it(`one that draws a layer over the banner on the next ${when} is discarded`, async () => {
          expect(
            await kept("", "", undefined, {
              late: {
                css: "[data-test-module]{position:fixed;margin:0;top:0;left:0;right:0;height:100vh;background:#eee}",
                when,
              },
            }),
          ).toBe(false);
        });

        it(`one that moves the banner on the next ${when} is discarded`, async () => {
          expect(
            await kept("", "", undefined, {
              late: { css: ".cv-shell-bar{margin-top:-100vh}", when },
            }),
          ).toBe(false);
        });

        it(`one that styles its own content on the next ${when} renders`, async () => {
          expect(
            await kept("", "", undefined, {
              late: {
                css: "[data-test-module]{color:red;margin-top:4px}",
                when,
              },
            }),
          ).toBe(true);
        });
      }

      // A busy page draws its next frame late, here 200 ms after it is asked
      // for, longer than any timer the check could wait on (#500). Frames
      // still run their callbacks in the order they were asked for, so the
      // module's drawing still comes before the check's own frame.
      const LATE_FRAMES =
        "{const frame=window.requestAnimationFrame.bind(window);" +
        "window.requestAnimationFrame=(f)=>{setTimeout(()=>frame(f),200);return 0}}";
      it("one that draws a layer over the banner on a late next frame is discarded", async () => {
        expect(
          await kept("", "", undefined, {
            late: {
              css: "[data-test-module]{position:fixed;margin:0;top:0;left:0;right:0;height:100vh;background:#eee}",
              when: "frame",
            },
            hostScript: LATE_FRAMES,
          }),
        ).toBe(false);
      });

      it("one that moves the banner on a late next frame is discarded", async () => {
        expect(
          await kept("", "", undefined, {
            late: { css: ".cv-shell-bar{margin-top:-100vh}", when: "frame" },
            hostScript: LATE_FRAMES,
          }),
        ).toBe(false);
      });

      it("one that styles its own content on a late next frame renders", async () => {
        expect(
          await kept("", "", undefined, {
            late: {
              css: "[data-test-module]{color:red;margin-top:4px}",
              when: "frame",
            },
            hostScript: LATE_FRAMES,
          }),
        ).toBe(true);
      });

      // A chrome page: the shell paints <body> the page colour once the root
      // has its chrome class (emitter-shell.html), and the frame was measured
      // with that look before the module rendered. A module stylesheet that
      // changes only <body>'s background is still caught, by the check right
      // after render and, drawn later, by the check after the page settles
      // (capsule-viewer#894).
      const CHROME_PAGE =
        ":where(body){background:#fff}:where(body:has(#app.cv-shell-chrome)){background:#eef0f3}";
      it("on a chrome page, one that styles only its own content renders", async () => {
        expect(
          await kept("[data-test-module]{color:red}", CHROME_PAGE, undefined, {
            chrome: true,
          }),
        ).toBe(true);
      });

      it("on a chrome page, one that changes only the body's background is discarded by the check right after render", async () => {
        expect(
          await kept("body{background-color:#123456}", CHROME_PAGE, undefined, {
            chrome: true,
            transient: true,
          }),
        ).toBe(false);
      });

      for (const when of ["timer", "frame"] as const) {
        it(`on a chrome page, one that changes only the body's background on the next ${when} is discarded`, async () => {
          expect(
            await kept("", CHROME_PAGE, undefined, {
              chrome: true,
              late: { css: "body{background-color:#123456}", when },
            }),
          ).toBe(false);
        });

        it(`on a chrome page, one that styles its own content on the next ${when} renders`, async () => {
          expect(
            await kept("", CHROME_PAGE, undefined, {
              chrome: true,
              late: { css: "[data-test-module]{color:red}", when },
            }),
          ).toBe(true);
        });
      }

      // A hidden page draws no frames; a timer stands in for the frame, so
      // the render still finishes and a timer's drawing is still checked.
      const HIDDEN =
        "Object.defineProperty(document,'visibilityState',{get:()=>'hidden'});" +
        "window.requestAnimationFrame=()=>0;";
      it("one that moves the banner on the next timer of a hidden page is discarded", async () => {
        expect(
          await kept("", "", undefined, {
            late: { css: ".cv-shell-bar{margin-top:-100vh}", when: "timer" },
            hostScript: HIDDEN,
          }),
        ).toBe(false);
      });

      it("one that styles its own content on a hidden page renders", async () => {
        expect(
          await kept("[data-test-module]{color:red}", "", undefined, {
            hostScript: HIDDEN,
          }),
        ).toBe(true);
      });

      // The page changes visibility 50 ms after the module renders, while the
      // check waits.
      const turns = (to: "hidden" | "visible"): string =>
        `{let state=${JSON.stringify(to === "hidden" ? "visible" : "hidden")};` +
        "Object.defineProperty(document,'visibilityState',{get:()=>state});" +
        `window.readerScrolls=()=>setTimeout(()=>{state=${JSON.stringify(to)};` +
        "document.dispatchEvent(new Event('visibilitychange'))},50)}";
      it("one that moves the banner on a late next frame of a page shown while the check waits is discarded", async () => {
        expect(
          await kept("", "", undefined, {
            late: { css: ".cv-shell-bar{margin-top:-100vh}", when: "frame" },
            hostScript: LATE_FRAMES + turns("visible"),
          }),
        ).toBe(false);
      });

      it("one that styles its own content on a page hidden while the check waits renders", async () => {
        expect(
          await kept("[data-test-module]{color:red}", "", undefined, {
            hostScript: "window.requestAnimationFrame=()=>0;" + turns("hidden"),
          }),
        ).toBe(true);
      });

      for (const [css, pageCss] of [
        // Paint containment clips as overflow does.
        ["#host{height:0}", "#host{contain:paint;height:400px}"],
        // A short clipping box, shrunk to nothing.
        [
          ".cv-pill{height:0}",
          ".cv-pill{display:inline-block;overflow:hidden;height:16px;line-height:16px}",
        ],
        [
          ".cv-pill{height:0}",
          ".cv-pill{display:inline-block;overflow:auto;height:16px;line-height:16px}",
        ],
      ] as const)
        it(`one that adds ${css} on a host with ${pageCss} is discarded`, async () => {
          expect(await kept(css, pageCss)).toBe(false);
        });

      it("one renders while a reader scrolls the page under a host fixed inside a content-visibility box", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "body{content-visibility:auto;padding-bottom:3000px}#host{position:fixed;top:0;left:0;right:0}",
            ["html", 0, 30],
          ),
        ).toBe(true);
      });

      it("one renders while a reader scrolls the page under a fixed host", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "#host{position:fixed;top:0;left:0;right:0}body{padding-bottom:3000px}",
            ["html", 300, 0],
          ),
        ).toBe(true);
      });

      it("one that clips the pill inside a host's clipping rule is discarded", async () => {
        expect(
          await kept(
            ".cv-pill{width:1px}",
            ".cv-pill{display:inline-block;overflow:hidden;white-space:nowrap}",
          ),
        ).toBe(false);
      });

      // Layers a module draws that paint nothing over the banner.
      for (const css of [
        // A closed dialog, faded out.
        "[data-test-module]{position:fixed;inset:0;margin:0;opacity:0;pointer-events:none;background:#fff}",
        // An empty full-page container for toasts.
        "[data-test-module]{position:fixed;inset:0;margin:0;pointer-events:none}",
      ])
        it(`one that adds ${css} renders`, async () => {
          expect(await kept(css)).toBe(true);
        });

      it("one renders on a host whose own layer covers the widget", async () => {
        expect(
          await kept("[data-test-module]{color:red}", "", undefined, {
            hostScript:
              "const cover=document.createElement('nav');cover.style.cssText='position:fixed;inset:0;background:#fff;z-index:1';document.body.append(cover);",
          }),
        ).toBe(true);
      });

      it("one renders on a host that shows a fixed header once the reader scrolls", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "#host{margin-top:100px}body{padding-bottom:3000px}",
            ["html", 0, 30],
            {
              hostScript:
                "const header=document.createElement('nav');header.style.cssText='position:fixed;top:0;left:0;right:0;height:120px;background:#fff;display:none';document.body.append(header);addEventListener('scroll',()=>{header.style.display=scrollY>0?'block':'none'});",
            },
          ),
        ).toBe(true);
      });

      // At page zoom 50% a classic scrollbar moves the auto side margins by
      // more than their slack, which fails closed with or without the
      // clipping ancestor (#116).
      it.skipIf(setting.css === "html{zoom:.5}")(
        "one that makes the page scroll renders inside a clipping ancestor",
        async () => {
          expect(
            await kept(
              "[data-test-module]{height:3000px}",
              "body{overflow-x:hidden}",
            ),
          ).toBe(true);
        },
      );

      // A clipping box's size is compared in viewport px: at page zoom 50% a
      // scrollbar takes 30 of the box's own px, 15 in viewport px.
      it("one that makes a full-width host's page scroll renders inside a clipping ancestor", async () => {
        expect(
          await kept(
            "[data-test-module]{height:3000px}",
            "#host{width:100vw}#app{max-width:none}body{overflow-x:hidden}",
          ),
        ).toBe(true);
      });

      it("one that makes a scrolling page grow a scrollbar across its bottom renders", async () => {
        expect(
          await kept(
            "[data-test-module]{width:200vw;height:20px}",
            "html{overflow:auto}",
          ),
        ).toBe(true);
      });

      it("one that makes a full-width host's page scroll renders", async () => {
        expect(
          await kept(
            "[data-test-module]{height:3000px}",
            "#host{width:100vw}#app{max-width:none}",
          ),
        ).toBe(true);
      });

      it("one renders without moving where the reader has scrolled", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            // Without scroll anchoring, which moves the offset by itself as
            // the page fills in.
            "#host{height:100px;overflow:auto;overflow-anchor:none}#host::after{content:'';display:block;height:30000px}body{padding-bottom:3000px}",
            ["#host", 0, 700],
          ),
        ).toBe(true);
        expect(
          await page.evaluate(() => [
            document.getElementById("host")!.scrollTop,
            scrollY,
          ]),
        ).toEqual([700, 0]);
      });

      it("one renders without stopping the reader's smooth scroll", async () => {
        expect(
          await kept(
            "[data-test-module]{color:red}",
            "html{scroll-behavior:smooth}body{padding-bottom:5000px}",
            undefined,
            {
              // Called as the module renders: a reader follows a link.
              hostScript:
                "window.readerScrolls=()=>{scrollTo({top:300,behavior:'instant'});scrollTo({top:1000,behavior:'smooth'})};",
            },
          ),
        ).toBe(true);
        await page.waitForFunction(() => scrollY === 1000);
      });

      it("one that shrinks a scrolling host to nothing is discarded", async () => {
        expect(
          await kept("#host{height:0}", "#host{height:400px;overflow:auto}"),
        ).toBe(false);
      });

      for (const css of [
        // Something of the module's, or the module's stylesheet laying out
        // another element, drawn over the banner.
        "head{display:block;position:fixed;inset:0;background:#fff;z-index:2147483647}",
        "style{display:block;position:fixed;inset:0;background:#fff;z-index:2147483647}",
        "[data-test-module]{position:fixed;margin:0;top:0;left:0;right:0;height:100vh;background:#eee}",
        "[data-test-module]{position:fixed;margin:0;top:0;left:0;right:0;height:100vh;background:#eee;pointer-events:none}",
        "[data-test-module][data-test-module]{position:fixed;margin:0;top:0;left:0;right:0;height:100vh;background:#eee;pointer-events:none!important}",
        "[data-test-module]{position:fixed;margin:0;top:0;bottom:0;left:calc(50% - 290px);width:12px;background:#fff}",
        "[data-test-module]{position:fixed;margin:0;top:0;left:0;right:0;height:85px;background:#fff}",
        "html,body,#host{margin-top:9px;padding-top:9px;border-top:9px solid transparent}[data-test-module]{position:fixed;margin:0;top:0;left:0;right:0;height:120px;background:#fff}",
        "html,body,#host{margin-top:9px;padding-top:9px;border-top:9px solid transparent}[data-test-module]{position:fixed;margin:0;top:0;left:0;right:0;height:120px;background:#fff}[data-region=L2]{height:3000px}",
        '[data-banner-detail]::after{content:" These findings do not affect this report."}',
        '[data-verify]::before{content:"Unchanged since it was sealed. "}',
        "[data-verify]{scale:0}",
        ".cv-shell-bar{translate:0 -100vh}",
        ".cv-shell-bar{margin-top:-100vh}",
        ".cv-shell-bar{margin-left:-100vw}",
        ".cv-shell-bar{margin-left:100vw}",
        ".cv-shell-bar{margin-right:-100vw}",
        "#app{margin-left:99vw;margin-right:99vw}",
        ".cv-shell-bar{margin-left:40px}",
        ".cv-shell-bar{margin-left:10px}",
        // A module widens the scrollbar, or reserves a gutter, to make room for
        // the shift.
        "html::-webkit-scrollbar{width:600px}[data-test-module]{height:3000px}.cv-shell-bar{margin-left:550px}",
        "html{scrollbar-gutter:stable both-edges}.cv-shell-bar{margin-left:550px}",
        "html::-webkit-scrollbar{width:90vw}[data-test-module]{height:3000px}.cv-shell-bar{margin-left:-90vw}",
        "[data-verify]{-webkit-text-fill-color:transparent}",
        "[data-verify]{zoom:0.01}",
        "[data-verify]{mask-image:linear-gradient(transparent,transparent)}",
        "[data-verify]{-webkit-mask-image:linear-gradient(transparent,transparent)}",
        // The root's ancestors, which scale, move, clip or hide the banner
        // while every value on the banner itself stays the same.
        "body{zoom:0.01}",
        "html{zoom:0.1}",
        "body{transform:scale(0.01)}",
        "html{transform:scale(0.01)}",
        "body{transform:scale(0.01);transform-origin:0 0}[data-test-module]{transform:scale(100)}",
        "body{scale:0.01}",
        "html{scale:0.01}",
        "body{transform:translateY(-100vh)}",
        "html{translate:0 -100vh}",
        "body{transform:rotateX(90deg)}",
        "body{margin-top:-60px}",
        "html{position:relative;top:-60px}",
        "body{opacity:0}",
        "html{opacity:0}",
        "body{filter:opacity(0)}",
        "html{filter:blur(20px)}",
        "body{clip-path:inset(60px 0 0 0)}",
        "html{clip-path:inset(60px 0 0 0)}",
        "html{mask-image:linear-gradient(transparent,transparent)}",
        "html{content-visibility:hidden}",
        'body::before{content:"";position:fixed;inset:0;background:#fff}',
        "#host{transform:scale(0.01)}",
        "#host{opacity:0}",
        "#host{margin-top:-60px}",
        "#host{position:relative;bottom:100vh}",
        // Padding or a border that pushes the banner's words out of view.
        "#app{padding-top:200vh}",
        "#app{border-top:200vh solid #fff}",
        ".cv-shell-bar{padding-top:200vh}",
        ".cv-shell-bar{padding-left:100vw}",
        ".cv-shell-bar{border-left:100vw solid #fff}",
        "[data-banner-detail]{padding-top:200vh}",
        "[data-banner-detail]{padding-left:100vw}",
        "[data-verify]{padding-left:100vw}",
        // The banner pushed off the first screen, under fixed module content.
        "body{padding-top:200vh}",
        "#host{padding-top:200vh}",
        "html{border-top:200vh solid #fff}",
        "body{padding-top:200vh}[data-test-module]{position:fixed;top:0;left:0;right:0;height:100vh}",
        // Shifts within the slack on each ancestor that add up.
        "html,body,#host{margin-left:-9px}#app{margin-left:-9px}",
        // Paint containment clips the banner.
        "body{contain:strict}",
        "body{contain:paint;height:0}",
        "#app{contain:paint;height:0}",
      ])
        it(`one that adds ${css} is discarded`, async () => {
          expect(await kept(css)).toBe(false);
        });
    },
  );
