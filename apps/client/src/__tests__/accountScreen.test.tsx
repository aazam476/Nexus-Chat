import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { strFromU8, unzipSync } from "fflate";
import { router } from "expo-router";

import AccountScreen from "../../app/account";
import { saveReceivedFile } from "../platform/files";
import { fakeServer, type FakeServer } from "../testing/fakeServer";
import { readyMessenger } from "../testing/messengers";
import { ada, fakeConnection, fakeMessaging, renderWithApp } from "../testing/renderWithApp";
import { FakeInstance } from "../testing/fakeDelivery";

jest.setTimeout(60_000);
jest.mock("../platform/files", () => ({ saveReceivedFile: jest.fn().mockResolvedValue(undefined) }));

const deletion = "/api/v1/users/me/deletion";
const scheduled = { requestedAt: "2026-12-24T10:00:00Z", deleteAfter: "2027-01-23T10:00:00Z" };

function answerAccount(server: FakeServer): void {
  server.answer("GET /api/v1/users/me", { status: 200, body: ada });
  server.answer("GET /api/v1/privacy", { status: 200, body: { allowDirectMessages: "everyone" } });
  server.answer("GET /api/v1/friends", { status: 200, body: [] });
  server.answer("GET /api/v1/blocks", { status: 200, body: [] });
  server.answer("GET /api/v1/notifications/preferences", { status: 200, body: { doNotDisturb: false } });
  server.answer("GET /api/v1/notifications/scopes", { status: 200, body: [] });
  server.answer("GET /api/v1/servers", { status: 200, body: [] });
  server.answer("GET /api/v1/conversations", { status: 200, body: [] });
}

async function open(answers: (server: FakeServer) => void, ready = true): Promise<FakeServer> {
  const server = fakeServer();
  answers(server);
  const messaging = ready
    ? fakeMessaging({
        status: "ready",
        messenger: await readyMessenger(new FakeInstance(), ada, "ada-laptop"),
      })
    : fakeMessaging();
  await renderWithApp(<AccountScreen />, fakeConnection(server, { user: ada }), messaging);
  return server;
}

describe("the account screen", () => {
  it("builds the export on the device and saves it as a ZIP", async () => {
    await open((server) => {
      answerAccount(server);
      server.answer(`GET ${deletion}`, { status: 404, body: { code: "not_scheduled" } });
    });
    await fireEvent.press(await screen.findByTestId("export-start"));
    expect(await screen.findByText("Your export is ready.")).toBeOnTheScreen();
    const [name, mime, bytes] = jest.mocked(saveReceivedFile).mock.calls[0] ?? [];
    expect(name).toMatch(/^nexus-chat-export-\d{4}-\d{2}-\d{2}\.zip$/);
    expect(mime).toBe("application/zip");
    const files = unzipSync(bytes as Uint8Array);
    expect(JSON.parse(strFromU8(files["account.json"] ?? new Uint8Array()))).toMatchObject({
      user: { username: "ada" },
      privacy: { allowDirectMessages: "everyone" },
    });
    await fireEvent.press(screen.getByTestId("account-back"));
    expect(router.back).toHaveBeenCalled();
  });

  it("says when the export fails, and that messages are missing before messaging is set up", async () => {
    jest.mocked(saveReceivedFile).mockRejectedValueOnce(new Error("disk full"));
    await open((server) => {
      answerAccount(server);
      server.answer(`GET ${deletion}`, { status: 404, body: { code: "not_scheduled" } });
    }, false);
    expect(await screen.findByText(/no messages/)).toBeOnTheScreen();
    await fireEvent.press(screen.getByTestId("export-start"));
    expect(await screen.findByText(/could not be made/)).toBeOnTheScreen();
  });

  it("asks for the password, explains refusals, then schedules the deletion", async () => {
    const server = await open((fake) => {
      fake.answer(`GET ${deletion}`, { status: 404, body: { code: "not_scheduled" } });
      fake.answer("POST /api/v1/auth/reauthenticate", { status: 204 });
    });
    server.answer(`POST ${deletion}`, {
      status: 409,
      body: { code: "owns_servers", message: "", servers: [{ id: "s1", name: "Book club" }] },
    });
    await fireEvent.changeText(await screen.findByTestId("deletion-password"), "secret");
    await fireEvent.press(screen.getByTestId("deletion-start"));
    await fireEvent.press(screen.getByTestId("deletion-start-confirm"));
    expect(await screen.findByText(/Give these servers to another member/)).toBeOnTheScreen();
    expect(screen.getByTestId("deletion-problem")).toHaveTextContent(/Book club/);

    server.answer(`POST ${deletion}`, { status: 409, body: { code: "last_admin", message: "" } });
    await fireEvent.press(screen.getByTestId("deletion-start-confirm"));
    expect(await screen.findByText(/only admin of this instance/)).toBeOnTheScreen();

    server.answer(`POST ${deletion}`, { status: 200, body: scheduled });
    await fireEvent.press(screen.getByTestId("deletion-start-confirm"));
    expect(await screen.findByTestId("deletion-scheduled")).toHaveTextContent(/January 23, 2027/);
    expect(screen.queryByTestId("deletion-problem")).toBeNull();
  });

  it("shows a scheduled deletion and keeps the account", async () => {
    const server = await open((fake) => {
      fake.answer(`GET ${deletion}`, { status: 200, body: scheduled });
    });
    server.answer(`DELETE ${deletion}`, { status: 500, body: {} });
    await fireEvent.press(await screen.findByTestId("deletion-keep"));
    expect(await screen.findByText(/That did not work/)).toBeOnTheScreen();
    server.answer(`DELETE ${deletion}`, { status: 204 });
    await fireEvent.press(screen.getByTestId("deletion-keep"));
    expect(await screen.findByTestId("deletion-password")).toBeOnTheScreen();
  });

  it("explains a wrong password without calling the deletion, and skips the check with no password", async () => {
    const server = await open((fake) => {
      fake.answer(`GET ${deletion}`, { status: 404, body: { code: "not_scheduled" } });
      fake.answer("POST /api/v1/auth/reauthenticate", { status: 403, body: { code: "invalid_credentials" } });
      fake.answer(`POST ${deletion}`, { status: 403, body: { code: "reauthentication_required" } });
    });
    await fireEvent.changeText(await screen.findByTestId("deletion-password"), "wrong");
    await fireEvent.press(screen.getByTestId("deletion-start"));
    await fireEvent.press(screen.getByTestId("deletion-start-confirm"));
    expect(await screen.findByText("That password is not right.")).toBeOnTheScreen();
    expect(server.requests.some((request) => request.method === "POST" && request.path === deletion)).toBe(
      false,
    );

    await fireEvent.changeText(screen.getByTestId("deletion-password"), "");
    await fireEvent.press(screen.getByTestId("deletion-start-confirm"));
    await waitFor(() => {
      expect(screen.getByTestId("deletion-problem")).toHaveTextContent(/log out and log in again first/);
    });
  });
});
