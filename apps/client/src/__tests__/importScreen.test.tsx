import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { router } from "expo-router";
import { strToU8, zipSync } from "fflate";

import ImportScreen from "../../app/import";
import Servers from "../../app/servers";
import type { TimelineItem } from "../messaging/timeline";
import { pickExports } from "../platform/files";
import { MessageItem } from "../screens/conversation/MessageItem";
import { FakeInstance } from "../testing/fakeDelivery";
import { fakeServer } from "../testing/fakeServer";
import { ada, fakeConnection, fakeMessaging, renderWithApp } from "../testing/renderWithApp";
import { answerServer, bookClub, messengersInServer, serverId } from "../testing/servers";

jest.mock("../platform/files", () => ({ pickExports: jest.fn() }));
jest.setTimeout(60_000);

const picked = jest.mocked(pickExports);

function slackExport(): { name: string; bytes: Uint8Array } {
  const json = (value: unknown) => strToU8(JSON.stringify(value));
  return {
    name: "Acme.zip",
    bytes: zipSync({
      "users.json": json([{ id: "U1", name: "ada", profile: { display_name: "Ada" } }]),
      "channels.json": json([{ id: "C1", name: "general", topic: { value: "" } }]),
      "general/2026-01-01.json": json([
        { type: "message", user: "U1", text: "Hello from Slack", ts: "1767258000.000100" },
      ]),
    }),
  };
}

async function open(ready = true) {
  const server = fakeServer();
  answerServer(server);
  server.answer("POST /api/v1/servers", { status: 201, body: bookClub() });
  const { ada: messenger } = await messengersInServer(new FakeInstance());
  await renderWithApp(
    <ImportScreen />,
    fakeConnection(server, { user: ada }),
    ready ? fakeMessaging({ status: "ready", messenger }) : fakeMessaging(),
  );
  return server;
}

describe("importing a chat history", () => {
  it("reads the export, shows what it holds, and imports it into a new server", async () => {
    const server = await open();
    picked.mockResolvedValue([slackExport()]);

    await fireEvent.press(screen.getByTestId("import-choose"));
    expect(await screen.findByText("A Slack export with 1 channel and 1 message.")).toBeOnTheScreen();
    expect(screen.getByText("1 message in #\u2068general\u2069")).toBeOnTheScreen();
    await fireEvent.changeText(screen.getByTestId("import-server-name"), "Acme archive");
    await fireEvent.press(screen.getByTestId("import-start"));

    expect(await screen.findByText("The import is finished.")).toBeOnTheScreen();
    expect(server.requests.find((request) => request.method === "POST")?.body).toEqual({
      name: "Acme archive",
      description: "Imported from Slack.",
    });
    await fireEvent.press(screen.getByTestId("import-open-server"));
    expect(router.replace).toHaveBeenCalledWith({ pathname: "/server/[id]", params: { id: serverId } });
  });

  it("explains an export it cannot read, and a server it cannot create", async () => {
    const server = await open();
    picked.mockResolvedValue([{ name: "notes.txt", bytes: strToU8("hello") }]);
    await fireEvent.press(screen.getByTestId("import-choose"));
    expect(await screen.findByText(/^This is not a Slack export ZIP/)).toBeOnTheScreen();

    picked.mockResolvedValue([]);
    await fireEvent.press(screen.getByTestId("import-choose"));

    server.answer("POST /api/v1/servers", { status: 403, body: { code: "forbidden", message: "no" } });
    picked.mockResolvedValue([slackExport()]);
    await fireEvent.press(screen.getByTestId("import-choose"));
    await fireEvent.press(await screen.findByTestId("import-start"));
    expect(await screen.findByText("The server could not be created. Try again later.")).toBeOnTheScreen();
  });

  it("waits for encryption to be set up", async () => {
    await open(false);
    expect(screen.getByText(/^Set up encryption on this device first/)).toBeOnTheScreen();
  });

  it("is offered on the servers screen", async () => {
    const server = fakeServer();
    answerServer(server);
    await renderWithApp(<Servers />, fakeConnection(server, { user: ada }));
    await fireEvent.press(screen.getByTestId("server-import"));
    expect(router.push).toHaveBeenCalledWith("/import");
  });
});

describe("an imported message", () => {
  it("shows its original author and date, and who imported it", async () => {
    const item: TimelineItem = {
      id: "m1",
      sender: "ada",
      sentAt: "2026-11-01T10:00:00Z",
      text: "Hello from Slack",
      edited: false,
      deleted: false,
      attachments: [],
      reactions: [],
      imported: { source: "slack", author: "Grace Hopper", sentAt: "2019-05-04T09:30:00Z" },
    };
    const noop = () => undefined;
    await renderWithApp(
      <MessageItem
        item={item}
        replied={undefined}
        context={{ self: "ada", nameOf: () => "Ada", selected: false }}
        on={{ select: noop, reply: noop, edit: noop, delete: noop, react: noop }}
      />,
    );
    await waitFor(() => {
      expect(screen.getByText(/⁨Grace Hopper⁩/)).toBeOnTheScreen();
    });
    expect(screen.getByText(/from Slack, imported by Ada/)).toBeOnTheScreen();
    expect(screen.getByText(/2019/)).toBeOnTheScreen();
  });
});
