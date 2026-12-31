import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const env = process.env as Record<string, string>;
const explorer = env.EXPLORER_URL ?? "http://127.0.0.1:4101", wallet = env.WALLET_URL ?? "http://127.0.0.1:4102", password = "correct horse battery";

// In the rehearsal WANGERD is a script that knows home and node.
const home = env.WALLET_URL ? [] : ["--home", env.WANGER_HOME!], node = env.WALLET_URL ? [] : ["--node", env.WANGER_RPC!.replace("http", "tcp")];
const cli = (...args: string[]) => execFileSync(env.WANGERD!, [...args, ...home, ...node, "-o", "json"], { encoding: "utf8" });
let bobs: string | undefined;
const bob = () => (bobs ??= execFileSync(env.WANGERD!, ["keys", "show", "bob", "-a", ...home, "--keyring-backend", "test"], { encoding: "utf8" }).trim());

/** Fails the test on errors in the page, and records what leaves the browser. */
function watch(page: Page): { sent: string[] } {
  const sent: string[] = [];
  page.on("pageerror", (e) => { throw e; });
  page.on("console", (m) => { if (m.type() === "error" && /Content Security Policy|React/.test(m.text())) throw new Error(m.text()); });
  page.on("request", (r) => sent.push(r.url() + (r.postData() ?? "")));
  return { sent };
}

async function accessible(page: Page) {
  const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa"]).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(" ")}`)).toEqual([]);
}

async function useNetwork(page: Page) {
  if (env.WALLET_URL) return; // a deployment brings its own list
  const list = [{ name: "Test", chainId: env.WANGER_CHAIN_ID, api: "/api", faucet: "/faucet" }];
  await page.route("**/networks.json", (r) => r.fulfill({ json: list }));
}

const final = (page: Page) => expect(page.getByTestId("transaction")).toContainText("Final", { timeout: 30_000 });

test("wallet and explorer, from a new wallet to a vote", async ({ page, context }) => {
  const { sent } = watch(page);
  await useNetwork(page);
  await page.goto(wallet);
  await accessible(page);
  await page.getByRole("button", { name: "Create a wallet" }).click();
  const words = await page.getByTestId("words").locator("li").allTextContents();
  expect(words).toHaveLength(24);
  await page.getByRole("button", { name: "I have written them down" }).click();
  const asked = page.locator("input[data-word]");
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByLabel("Repeat the password").fill(password);
  for (let i = 0; i < 3; i++) await asked.nth(i).fill("wrong");
  await page.getByRole("button", { name: "Create a wallet" }).click();
  await expect(page.getByRole("alert")).toContainText("not right");
  for (let i = 0; i < 3; i++) await asked.nth(i).fill(words[Number(await asked.nth(i).getAttribute("data-word"))]!);
  await page.getByRole("button", { name: "Create a wallet" }).click();

  await page.getByRole("button", { name: "Get test tokens" }).click();
  await expect(page.getByTestId("balance")).toContainText("100 WANG", { timeout: 30_000 });
  await page.getByRole("link", { name: "Receive" }).click();
  const address = (await page.getByTestId("address").locator("bdi").textContent())!;
  expect(address).toMatch(/^wanger1/);
  await accessible(page);

  // Mistakes are found before anything is signed.
  await page.getByRole("link", { name: "Send", exact: true }).click();
  await page.getByLabel("To", { exact: true }).fill(address.slice(0, -1) + (address.endsWith("q") ? "p" : "q"));
  await page.getByLabel("Amount in WANG").fill("1,5");
  await page.getByRole("button", { name: "Check" }).click();
  await expect(page.getByRole("alert")).toContainText("no Wanger address");
  await page.getByLabel("To", { exact: true }).fill(bob());
  await page.getByRole("button", { name: "Check" }).click();
  await expect(page.getByRole("alert")).toContainText("Enter an amount");
  await page.getByLabel("Amount in WANG").fill("1000");
  await page.getByRole("button", { name: "Check" }).click();
  await expect(page.getByRole("alert")).toContainText("too small");

  await page.getByLabel("Amount in WANG").fill("1.5");
  await page.getByLabel("Memo").fill("<img src=x onerror=alert(1)>");
  await page.getByRole("button", { name: "Check" }).click();
  const review = page.getByRole("dialog");
  await expect(review).toContainText(bob());
  await expect(review).toContainText("1.5 WANG");
  await expect(review).toContainText(env.WANGER_CHAIN_ID!);
  await accessible(page);
  await review.getByRole("button", { name: "Cancel" }).click();
  expect(sent.filter((x) => x.includes("BROADCAST"))).toEqual([]);
  await page.getByRole("button", { name: "Check" }).click();
  await review.getByRole("button", { name: "Sign and send" }).click();
  await final(page);
  await expect(page.getByTestId("balance")).toContainText("98.49");
  const hash = (await page.getByTestId("transaction").locator("bdi").first().textContent())!;
  await page.getByRole("button", { name: "Close" }).click();
  await accessible(page);

  const look = await context.newPage();
  watch(look);
  await look.goto(explorer);
  await expect(look.getByTestId("height")).not.toBeEmpty();
  await accessible(look);
  await look.getByRole("searchbox").fill(hash);
  await look.getByRole("button", { name: "Search" }).click();
  await expect(look.getByRole("status")).toContainText("Final");
  await expect(look.getByText("1.5 WANG")).toBeVisible();
  await expect(look.getByText("<img src=x onerror=alert(1)>")).toBeVisible(); // text, not a picture
  await accessible(look);
  await look.getByRole("link", { name: address }).click();
  await expect(look.getByRole("cell", { name: "Transfer" }).first()).toBeVisible();
  await look.getByRole("searchbox").fill("nothing");
  await look.getByRole("button", { name: "Search" }).click();
  await expect(look.getByRole("alert")).toContainText("Not found");

  // Stake and vote.
  await page.getByRole("link", { name: "Stake" }).click();
  await page.getByLabel("Amount in WANG").fill("20");
  await page.getByRole("button", { name: "Check" }).click();
  await review.getByRole("button", { name: "Sign and send" }).click();
  await final(page);
  await expect(page.getByTestId("staked")).toContainText("20");
  await page.getByRole("button", { name: "Close" }).click();
  const proposal = `${env.WANGER_DIR}/proposal.json`;
  const { account } = await (await fetch(`${env.WANGER_REST}/cosmos/auth/v1beta1/module_accounts/gov`)).json();
  const authority = (account.value ?? account.base_account).address;
  const message = { "@type": "/wanger.fees.v1.MsgUpdateParams", authority, params: { min_gas_price: { denom: "uwang", amount: "0.03" } } };
  writeFileSync(proposal, JSON.stringify({ title: "A question", summary: "Do we agree?", deposit: "10000000uwang", messages: [message] }));
  const submitted = cli("tx", "gov", "submit-proposal", proposal, "--from", "alice", "--fees", "10000uwang", "--gas", "400000", "--yes", "--keyring-backend", "test", "--chain-id", env.WANGER_CHAIN_ID!);
  expect(JSON.parse(submitted), submitted).toMatchObject({ code: 0 });
  await page.getByRole("link", { name: "Vote" }).click();
  await page.getByLabel("Vote").selectOption("no");
  await page.getByRole("button", { name: "Check" }).click();
  await expect(review).toContainText("No");
  await review.getByRole("button", { name: "Sign and send" }).click();
  await final(page);
  const { proposals } = await page.evaluate(async () => (await fetch("/api/v1/proposals")).json());
  await look.goto(`${explorer}/#/proposal/${proposals.map((p: { id: string }) => Number(p.id)).sort((a: number, b: number) => b - a)[0]}`);
  await expect(look.getByText("20 WANG")).toBeVisible({ timeout: 15_000 });
  await expect(look.getByText("Refused")).toBeVisible({ timeout: 100_000 }); // the only vote was no
  for (const name of ["Blocks", "Transactions", "Validators", "Governance"]) {
    await look.getByRole("link", { name, exact: true }).click();
    await expect(look.getByRole("heading", { name })).toBeVisible();
    await expect(look.getByRole("row").nth(1)).toBeVisible();
    await accessible(look);
  }

  // The keys never left the browser and are not readable in its storage.
  const phrase = words.join(" "), storage = await page.evaluate(() => JSON.stringify(localStorage));
  for (const text of [...sent, storage]) expect(text.includes(phrase) || text.includes(password)).toBe(false);
  await page.reload();
  await page.getByLabel("Password").fill("wrong password!");
  await page.getByRole("button", { name: "Unlock" }).click();
  await expect(page.getByRole("alert")).toContainText("Wrong password");
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Unlock" }).click();
  await expect(page.getByTestId("balance")).toContainText("78.4");
});

test("a payment survives a network that is away and a closed page", async ({ page }) => {
  watch(page);
  await useNetwork(page);
  await page.goto(wallet);
  await page.getByRole("button", { name: "Import a wallet" }).click();
  await page.getByLabel("Recovery phrase").fill(readFileSync(`${env.WANGER_HOME}/alice.mnemonic`, "utf8"));
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByLabel("Repeat the password").fill(password);
  await page.getByRole("button", { name: "Import a wallet" }).click();
  await page.getByRole("link", { name: "Send", exact: true }).click();
  await page.getByLabel("To", { exact: true }).fill(bob());
  await page.getByLabel("Amount in WANG").fill("۲٫۵"); // Persian digits
  await page.getByRole("button", { name: "Check" }).click();
  await expect(page.getByRole("dialog")).toContainText("2.5 WANG");
  const broadcast = "**/node/cosmos/tx/v1beta1/txs";
  await page.route(broadcast, (r) => r.abort());
  await page.getByRole("dialog").getByRole("button", { name: "Sign and send" }).click();
  await expect(page.getByTestId("transaction")).toContainText("Pending");
  await expect(page.getByTestId("transaction")).toContainText("Do not send the same payment again");
  await page.getByRole("link", { name: "Send", exact: true }).click();
  await expect(page.getByText("Wait until the last transaction has ended.")).toBeVisible();
  await page.unroute(broadcast);
  await page.reload();
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Unlock" }).click();
  await final(page); // the same bytes were sent again
});

test("Persian, on a phone", async ({ browser }) => {
  const context = await browser.newContext({ locale: "fa-IR", viewport: { width: 375, height: 700 } });
  for (const [url, title] of [[explorer, "کاوشگر ونگر"], [wallet, "کیف پول ونگر"]] as const) {
    const page = await context.newPage();
    watch(page);
    await useNetwork(page);
    await page.goto(url);
    await expect(page.locator("html")).toHaveAttribute("dir", "rtl");
    await expect(page.getByRole("banner")).toContainText(title);
    await expect(page.getByRole("note")).toContainText("شبکهٔ آزمایشی");
    if (url === explorer) await expect(page.getByTestId("height")).toHaveText(/^[۰-۹٬]+$/);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "no sideways scrolling").toBe(true);
    await accessible(page);
    if (env.SHOTS) await page.screenshot({ path: `${env.SHOTS}/${url === explorer ? "explorer" : "wallet"}-fa.png`, fullPage: true });
    await page.getByRole("button", { name: "English" }).click();
    await expect(page.locator("html")).toHaveAttribute("dir", "ltr");
  }
});
