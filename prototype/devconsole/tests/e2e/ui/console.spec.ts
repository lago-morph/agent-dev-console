import { expect, test, type Locator, type Page } from "@playwright/test";

/*
 * What the console page shows, in a real browser: sign-in, the prototype header (simulated group,
 * switch, Clear database, Load test data, Dark mode switch), the themed test data in lists and detail pages, the
 * read-only and Credential-value behaviour for the "user" group, a user creating a Prompt, the
 * GitRepository form (https:// label, name filtering, derived egress, clone directory), and Admin
 * relate on a Worker's entries plus the delete rule for objects with relationships.
 * Access rules, validation and error codes are tested through the API (tests/e2e/api).
 *
 * Edge cases:
 * - Boundaries: an empty database (after Clear database: every nav count 0, every list empty); the
 *   full test data set (exact nav counts right after loading it). Size limits (Prompt > 64 KiB) are
 *   API behaviour, tested there.
 * - Text: the created Prompt's description has Unicode and HTML-like text, which must show as text,
 *   not markup; the list's link name matches exactly so "otter" is not confused with "otter-alpha".
 * - Order and time: not applicable (no paging; the app has no time-based behaviour).
 * - Access: signed-out screen; the simulated groups admin and user (New hidden on an admin-only
 *   kind, read-only form for an adminEdit object, Credential value displayable for a user when
 *   adminEdit is unset). Another person's data: not applicable, the console has no ownership.
 * - Repetition: switching groups back and forth flips label and button each time; the local mock
 *   user keeps its group between runs, so the suite first returns it to admin and restores it last.
 * - Failures: no console errors or uncaught page errors on any screen visited; capability failures
 *   are not reachable from the page (in-process tests cover them).
 *
 * The data is shared with the API e2e tests, so the data-resetting steps run in one serial block on
 * one page, objects created here have unique names, and counts are asserted only right after this
 * suite itself loaded or cleared the data.
 */

const TEST_DATA_COUNTS: Readonly<Record<string, number>> = {
  Workers: 5,
  Prompts: 4,
  Models: 5,
  Connections: 4,
  Endpoints: 5,
  GitRepositories: 4,
  Credentials: 6,
};

test.describe.configure({ mode: "serial" });

test.describe("console page", () => {
  let page: Page;
  const problems: string[] = [];

  const header = (): Locator => page.getByRole("banner");
  const navLink = (label: string): Locator => page.getByRole("navigation").getByRole("link", { name: new RegExp(`^${label} \\(\\d+\\)$`) });

  async function openList(label: string): Promise<void> {
    await navLink(label).click();
    await expect(page.getByRole("heading", { level: 2, name: label, exact: true })).toBeVisible();
  }

  async function openObject(listLabel: string, name: string): Promise<void> {
    await openList(listLabel);
    await page.getByRole("main").getByRole("link", { name, exact: true }).click();
    await expect(page.getByRole("heading", { level: 2 })).toHaveText(new RegExp(` ${name}$`));
  }

  async function switchTo(group: "admin" | "user"): Promise<void> {
    const other = group === "admin" ? "user" : "admin";
    await header().getByRole("button", { name: `Switch to ${group}` }).click();
    await expect(header().getByText(`Simulating group: ${group}`, { exact: true })).toBeVisible();
    await expect(header().getByRole("button", { name: `Switch to ${other}` })).toBeVisible();
  }

  test.beforeAll(async ({ browser, baseURL }) => {
    page = await browser.newPage(baseURL === undefined ? {} : { baseURL });
    page.on("dialog", (dialog) => void dialog.accept());
    page.on("pageerror", (error) => problems.push(`page error: ${error.message}`));
    page.on("console", (message) => {
      if (message.type() === "error") problems.push(`console error: ${message.text()}`);
    });
  });

  test.afterAll(async () => {
    await page.close();
  });

  test("signed out, the page offers only the sign-in button; signing in shows the prototype header", async () => {
    await page.goto("/");
    await expect(page.getByRole("heading", { name: "Agent Developer Console (simulated)" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Load test data" })).toHaveCount(0);

    await page.getByRole("button", { name: "Sign in with Cloudflare" }).click();
    const label = header().getByText(/^Simulating group: (admin|user)$/);
    await expect(label).toBeVisible();
    // The local mock user keeps its simulated group between runs: start from admin.
    if ((await label.textContent()) === "Simulating group: user") await switchTo("admin");

    await expect(header().getByText("Simulating group: admin", { exact: true })).toBeVisible();
    const switchButton = header().getByRole("button", { name: "Switch to user" });
    await expect(switchButton).toBeVisible();
    await expect(header().getByRole("button", { name: "Clear database" })).toBeVisible();
    await expect(header().getByRole("button", { name: "Load test data" })).toBeVisible();
    // The switch button sits below the label.
    const labelBox = await header().getByText("Simulating group: admin", { exact: true }).boundingBox();
    const buttonBox = await switchButton.boundingBox();
    expect(labelBox !== null && buttonBox !== null && buttonBox.y >= labelBox.y + labelBox.height).toBe(true);
  });

  test("Load test data fills the nav counts and lists with the themed data", async () => {
    await header().getByRole("button", { name: "Load test data" }).click();
    await expect(page.getByText("Test data loaded.")).toBeVisible();
    for (const [label, count] of Object.entries(TEST_DATA_COUNTS)) {
      await expect(page.getByRole("navigation").getByRole("link", { name: `${label} (${count})`, exact: true })).toBeVisible();
    }
    await openList("Workers");
    await expect(page.getByRole("main").getByRole("link", { name: "otter", exact: true })).toBeVisible();
    await expect(page.getByRole("link", { name: "New Worker" })).toBeVisible();
    await openList("Models");
    for (const name of ["alpha", "beta", "gamma", "delta", "epsilon"]) await expect(page.getByRole("main").getByRole("link", { name, exact: true })).toBeVisible();
    await expect(page.getByRole("link", { name: "New Model" })).toBeVisible();
    await openList("Credentials");
    await expect(page.getByRole("main").getByRole("link", { name: "birch", exact: true })).toBeVisible();
    // Values are never shown in lists.
    await expect(page.getByText("fake-bearer-birch", { exact: false })).toHaveCount(0);
  });

  test("the Dark mode switch at the top changes the theme and is remembered after a reload", async () => {
    const toggle = header().getByRole("switch", { name: "Dark mode" });
    await toggle.check();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    const bg = await page.locator("body").evaluate((n) => getComputedStyle(n).backgroundColor);
    expect(bg).toBe("rgb(15, 20, 26)");
    await page.reload();
    await expect(header().getByRole("switch", { name: "Dark mode" })).toBeChecked();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    await header().getByRole("switch", { name: "Dark mode" }).uncheck();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  });

  test("Worker otter shows its Runtime Agents and Endpoint URLs", async () => {
    await openObject("Workers", "otter");
    for (const agent of ["otter-alpha", "otter-gamma", "otter-delta"]) await expect(page.getByRole("cell", { name: agent, exact: true }).first()).toBeVisible();
    await expect(page.getByText("https://agents.internal.example.com/orion/otter-alpha", { exact: true })).toBeVisible();
    await expect(page.getByText("https://api.example.com/lyra/otter-gamma", { exact: true })).toBeVisible();
    await expect(page.getByText("https://api.example.com/draco/otter-delta", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: "Save" })).toBeEnabled();
  });

  test("Endpoint draco lists its subscribing Workers and their URLs", async () => {
    await openObject("Endpoints", "draco");
    await expect(page.getByRole("main").getByRole("link", { name: "otter", exact: true })).toBeVisible();
    await expect(page.getByRole("main").getByRole("link", { name: "lynx", exact: true })).toBeVisible();
    await expect(page.getByText("https://agents.internal.example.com/draco/lynx-beta", { exact: true })).toBeVisible();
  });

  test("as admin, a new GitRepository takes the URL after a fixed https:// and filters the name", async () => {
    await openList("GitRepositories");
    await page.getByRole("link", { name: "New GitRepository" }).click();
    const nameInput = page.getByLabel("Name", { exact: true });
    await nameInput.fill("My_Test Repo");
    await expect(nameInput).toHaveValue("mytestrepo");
    await expect(nameInput).toHaveAttribute("autocapitalize", "none");
    await expect(page.getByText("lowercase letters, digits and '-'", { exact: false }).first()).toBeVisible();
    await expect(page.getByText("/workspace/repos/mytestrepo", { exact: true })).toBeVisible();
    await expect(page.locator(".url-prefix").first()).toHaveText("https://");
    // No origins, rule names or method checkboxes for a GitRepository.
    await expect(page.getByRole("checkbox", { name: "TRACE" })).toHaveCount(0);
    await expect(page.getByText("Origin 1")).toHaveCount(0);
    await page.getByLabel("Remote URL", { exact: false }).fill("https://a.com/team/repo");
    await expect(page.getByLabel("Remote URL", { exact: false })).toHaveValue("a.com/team/repo");
    await expect(page.getByText("Egress: GET and POST to https://a.com under /team/repo", { exact: false })).toBeVisible();
    await page.getByRole("checkbox", { name: "Send a credential", exact: false }).check();
    await expect(page.getByText("GitHub: Basic, user name x-access-token", { exact: false })).toBeVisible();
    await page.getByRole("checkbox", { name: "Send a credential", exact: false }).uncheck();
    await page.getByRole("button", { name: "Create" }).click();
    await expect(page.getByText("GitRepository 'mytestrepo' created.")).toBeVisible();
    // A new object with no relationships can be deleted.
    await expect(page.getByRole("button", { name: "Delete" })).toBeEnabled();
  });

  test("as admin, Connection emerald explains default allow; adding a rule switches to default deny", async () => {
    await openObject("Connections", "emerald");
    await expect(page.getByText("No rules: every method on every path of this origin is allowed.", { exact: false })).toBeVisible();
    await page.getByRole("button", { name: "Add rule" }).click();
    await expect(page.getByText("Only requests matching a rule are allowed.", { exact: false })).toBeVisible();
    await expect(page.getByLabel("Rule 1 path prefix")).toHaveValue("/");
    await page.getByRole("button", { name: "Remove rule" }).click();
    await expect(page.getByText("No rules: every method on every path of this origin is allowed.", { exact: false })).toBeVisible();
    await expect(page.getByText("Sent on every request to every origin of this Connection.", { exact: false })).toBeVisible();
  });

  test("switching to user flips the header, hides New on Models and makes Model alpha read-only", async () => {
    await switchTo("user");
    await openList("Models");
    await expect(page.getByRole("link", { name: "New Model" })).toHaveCount(0);
    await expect(page.getByText("Only an admin can create a Model.")).toBeVisible();

    await openObject("Models", "alpha");
    await expect(page.getByText("Only an admin can edit this resource")).toBeVisible();
    await expect(page.getByLabel("Name", { exact: true })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Save" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Delete" })).toHaveCount(0);
    await expect(page.getByRole("checkbox", { name: "Admin edit" })).toBeChecked();
    await expect(page.getByRole("checkbox", { name: "Admin edit" })).toBeDisabled();

    // Switching back and forth keeps flipping label and button.
    await switchTo("admin");
    await expect(page.getByText("Only an admin can edit this resource")).toHaveCount(0);
    await switchTo("user");
    await expect(page.getByText("Only an admin can edit this resource")).toBeVisible();
  });

  test("as user, Worker lynx keeps its Admin relate entries locked and cannot be deleted", async () => {
    await openObject("Workers", "lynx");
    const models = page.locator(".subsection").filter({ has: page.getByRole("heading", { name: "Models", exact: true }) });
    const epsilonRow = models.locator(".picker-row").filter({ has: page.getByRole("link", { name: "epsilon", exact: true }) });
    const betaRow = models.locator(".picker-row").filter({ has: page.getByRole("link", { name: "beta", exact: true }) });
    await expect(epsilonRow.getByRole("checkbox").first()).toBeDisabled();
    await expect(epsilonRow.getByRole("checkbox", { name: "Admin relate" })).toBeChecked();
    await expect(betaRow.getByRole("checkbox").first()).toBeEnabled();
    await expect(betaRow.getByRole("checkbox", { name: "Admin relate" })).toBeDisabled();
    // A disabled checkbox's label is greyed out too.
    const color = await betaRow.locator("label.relate").evaluate((n) => getComputedStyle(n).color);
    expect(color).toBe("rgb(152, 162, 179)");
    await expect(page.getByRole("button", { name: "Delete" })).toBeDisabled();
    await expect(page.getByText("Cannot be deleted while it has relationships", { exact: false })).toBeVisible();
    // The locked first prompt entry cannot be removed but can be moved down.
    const firstEntry = page.locator(".chain-item").first();
    await expect(firstEntry.getByRole("button", { name: "Remove" })).toBeDisabled();
    await expect(firstEntry.getByRole("button", { name: "↓" })).toBeEnabled();
  });

  test("as user, creating a Prompt through the form shows it in the list", async () => {
    const name = `ui-prompt-${crypto.randomUUID().slice(0, 8)}`;
    const description = "Ünïcödé <b>not bold</b> & more";
    await openList("Prompts");
    await page.getByRole("link", { name: "New Prompt" }).click();
    await expect(page.getByRole("heading", { level: 2, name: "New Prompt" })).toBeVisible();
    await expect(page.getByRole("checkbox", { name: "Admin edit" })).toBeDisabled();
    await page.getByLabel("Name", { exact: true }).fill(name);
    await page.getByLabel("Description", { exact: true }).fill(description);
    await page.getByLabel("Text", { exact: true }).fill("Answer in one sentence.");
    await page.getByRole("button", { name: "Create" }).click();
    await expect(page.getByText(`Prompt '${name}' created.`)).toBeVisible();
    await expect(page.getByRole("heading", { level: 2 })).toHaveText(`Prompt ${name}`);

    await openList("Prompts");
    const row = page.getByRole("row").filter({ has: page.getByRole("link", { name, exact: true }) });
    await expect(row).toBeVisible();
    await expect(row.getByRole("cell", { name: description, exact: true })).toBeVisible();
  });

  test("as user, Credential birch (adminEdit unset) displays its value", async () => {
    await openObject("Credentials", "birch");
    await expect(page.getByText("Only an admin can edit this resource")).toHaveCount(0);
    const value = page.getByLabel("Value", { exact: true });
    await expect(value).toHaveValue("");
    await page.getByRole("button", { name: "Display" }).click();
    await expect(value).toHaveValue("fake-bearer-birch-1111111111111111");
    await expect(page.getByRole("button", { name: "Hide" })).toBeVisible();

    // An adminEdit Credential stays masked for a user.
    await openObject("Credentials", "oak");
    await expect(page.getByLabel("Value", { exact: true })).toHaveValue("•••• (admin only)");
    await expect(page.getByRole("button", { name: "Display" })).toHaveCount(0);
  });

  test("Clear database empties every list", async () => {
    await header().getByRole("button", { name: "Clear database" }).click();
    await expect(page.getByText("Database cleared.")).toBeVisible();
    for (const label of Object.keys(TEST_DATA_COUNTS)) {
      await expect(page.getByRole("navigation").getByRole("link", { name: `${label} (0)`, exact: true })).toBeVisible();
    }
    await openList("Workers");
    await expect(page.getByText("No Worker yet.")).toBeVisible();
    await openList("Credentials");
    await expect(page.getByText("No Credential yet.")).toBeVisible();
  });

  test("the suite leaves the mock user as admin, with no console errors on any screen", async () => {
    await switchTo("admin");
    expect(problems).toEqual([]);
  });
});
