// SCRUM-79: axe WCAG 2.1 AA, keyboard entry, and narrow viewport checks.
// Color contrast is included through axe's wcag21aa rules (color-contrast).

const setting = (name) => Cypress.expose(name);
const publicPages = [
  ["home", "/"],
  ["search results", "/results?q=paracetamol&place=thimphu"],
  ["patient registration", "/register"],
  ["login", "/login"],
  ["password reset", "/forgot-password"],
  ["pharmacy registration", "/register/pharmacy"],
  // Reserving needs an account, so a signed-out visitor is sent to log in first.
  ["reserve without selected pharmacy (asks to log in)", "/reserve", "/login"],
  ["pharmacy details", "/pharmacy/40000000-0000-4000-8000-000000000001"],
];

function checkPage(name, path, expectedPath = path.split("?")[0]) {
  it(`${name} has no serious or critical WCAG 2.1 AA violations`, () => {
    cy.visit(path);
    cy.location("pathname").should("eq", expectedPath);
    cy.get("main").should("be.visible");
    cy.checkAccessibility();
  });
}

describe("Accessibility: public patient pages", () => {
  for (const [name, path, expectedPath] of publicPages) checkPage(name, path, expectedPath);

  it("starts keyboard navigation at the visible skip link", () => {
    cy.visit("/");
    cy.press(Cypress.Keyboard.Keys.TAB);
    cy.focused().should("have.attr", "href", "#main").and("be.visible");
    cy.press(Cypress.Keyboard.Keys.ENTER);
    cy.location("hash").should("eq", "#main");
  });

  it("keeps the home page usable at a narrow phone viewport", () => {
    cy.viewport(360, 800);
    cy.visit("/");
    cy.get("main").should("be.visible");
    cy.document().its("documentElement.scrollWidth").should("be.lte", 360);
    cy.checkAccessibility();
  });
});

describe("Accessibility: signed-in patient pages", () => {
  beforeEach(() => cy.signUpPatient());

  for (const [name, path] of [
    ["holds", "/holds"],
    ["watchlist", "/watchlist"],
    ["profile", "/profile"],
    ["reserve", "/reserve"],
  ]) {
    checkPage(name, path);
  }

  checkPage("hold details", "/holds/accessibility-check-no-such-hold");
});

describe("Accessibility: pharmacy dashboard pages", () => {
  beforeEach(() => {
    cy.clearCookies();
    cy.env(["pharmacistPassword"]).then(({ pharmacistPassword }) => {
      cy.visit(`/login?next=${encodeURIComponent("/pharmacy-portal")}`);
      cy.get("input[name=email]").type(setting("pharmacistEmail"));
      cy.get("input[name=password]").type(pharmacistPassword, { log: false });
      cy.contains("form button", "Log in").click();
      cy.location("pathname").should("eq", "/pharmacy-portal");
    });
  });

  for (const [name, path] of [
    ["dashboard overview", "/pharmacy-portal"],
    ["dashboard holds", "/pharmacy-portal/holds"],
    ["dashboard stock", "/pharmacy-portal/stock"],
    ["dashboard upload", "/pharmacy-portal/upload"],
  ]) checkPage(name, path);
});

describe("Accessibility: admin dashboard", () => {
  beforeEach(() => {
    cy.clearCookies();
    cy.env(["pharmacistPassword"]).then(({ pharmacistPassword }) => {
      cy.visit(`/login?next=${encodeURIComponent("/admin")}`);
      cy.get("input[name=email]").type(setting("adminEmail"));
      cy.get("input[name=password]").type(pharmacistPassword, { log: false });
      cy.contains("form button", "Log in").click();
      cy.location("pathname").should("eq", "/admin");
    });
  });

  for (const status of ["pending", "verified", "rejected", "suspended"]) {
    checkPage(`admin dashboard (${status})`, `/admin?status=${status}`);
  }
});
