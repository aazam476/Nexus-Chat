import { audiencesOf } from "../servers/audiences";
import { runImport, ImportFailure } from "../import/run";
import type { ImportedWorkspace } from "../import/model";
import { FakeInstance } from "../testing/fakeDelivery";
import { fakeServer, type FakeServer } from "../testing/fakeServer";
import {
  answerServer,
  audienceId,
  bookClub,
  bookClubMembers,
  general,
  messengersInServer,
  serverId,
} from "../testing/servers";

jest.setTimeout(60_000);

/** A second text channel in Book club's audience, which the import creates. */
const random = "0195f0e0-0000-7000-8000-00000000c002";

const workspace: ImportedWorkspace = {
  source: "slack",
  name: "Acme",
  channels: [
    {
      name: "general",
      topic: "",
      messages: [
        { key: "1", author: "Ada Lovelace", sentAt: "2026-01-01T09:00:00.000Z", text: "Root" },
        { key: "2", author: "Grace Hopper", sentAt: "2026-01-01T09:01:00.000Z", text: "Reply", thread: "1" },
        {
          key: "3",
          author: "Linus",
          sentAt: "2026-01-01T09:02:00.000Z",
          text: "Lost reply",
          thread: "missing",
        },
      ],
    },
    {
      name: "random",
      topic: "Anything",
      messages: [
        { key: "4", author: "Ada Lovelace", sentAt: "2026-01-02T09:00:00.000Z", text: "x".repeat(4500) },
      ],
    },
  ],
};

/** Book club once the import added #random to its audience. */
function withRandom() {
  const details = bookClub();
  const general = details.channels[1];
  if (general !== undefined) {
    details.channels.push({ ...general, id: random, name: "random-new", topic: "Anything" });
  }
  return details;
}

/** The fake API for creating Book club and its #random. */
function api(answers: (server: FakeServer) => void = () => undefined): FakeServer {
  const server = fakeServer();
  const details = withRandom();
  answerServer(server, details);
  server.answer("POST /api/v1/servers", { status: 201, body: details });
  server.answer(`POST /api/v1/servers/${serverId}/channels`, { status: 201, body: { id: random } });
  answers(server);
  return server;
}

async function texts(messenger: Awaited<ReturnType<typeof messengersInServer>>["grace"], channelId: string) {
  await messenger.sync(audienceId);
  return (await messenger.messages(channelId)).flatMap((message) =>
    message.payload.kind === "text"
      ? [{ text: message.payload.text.length, imported: message.payload.imported, thread: message.thread }]
      : [],
  );
}

describe("importing into a new server", () => {
  it("sends every message encrypted, labelled with its author and time, keeping threads", async () => {
    const instance = new FakeInstance();
    instance.addChannel(random, audienceId);
    const { ada, grace } = await messengersInServer(instance);
    const server = api();
    const progress: number[] = [];

    const id = await runImport({
      client: server.client,
      messenger: ada,
      workspace,
      description: "Imported from Slack.",
      onProgress: ({ sent, total }) => progress.push(sent / total),
    });

    expect(id).toBe(serverId);
    expect(progress).toEqual([0.25, 0.5, 0.75, 1]);
    const created = server.requests.filter((request) => request.method === "POST");
    expect(created.map((request) => request.body)).toEqual([
      { name: "Acme", description: "Imported from Slack." },
      { kind: "text", name: "random", topic: "Anything", parentId: "cat-text" },
    ]);
    // Grace's app learns of #random when it loads the server again.
    const [audience] = audiencesOf(withRandom(), bookClubMembers);
    if (audience !== undefined) {
      await grace.openAudience(
        audience,
        bookClubMembers.map((member) => member.user),
      );
    }
    const inGeneral = await texts(grace, general);
    expect(inGeneral.map((message) => message.imported?.author)).toEqual([
      "Ada Lovelace",
      "Grace Hopper",
      "Linus",
    ]);
    expect(inGeneral[0]?.imported).toEqual({
      source: "slack",
      author: "Ada Lovelace",
      sentAt: "2026-01-01T09:00:00.000Z",
    });
    expect(inGeneral[1]?.thread).toBeDefined();
    expect(inGeneral[2]?.thread).toBeUndefined();
    expect((await texts(grace, random)).map((message) => message.text)).toEqual([4000, 500]);
  });

  it("stops between messages when asked, keeping what was sent", async () => {
    const instance = new FakeInstance();
    instance.addChannel(random, audienceId);
    const { ada, grace } = await messengersInServer(instance);
    const stop = new AbortController();

    await runImport({
      client: api().client,
      messenger: ada,
      workspace,
      description: "",
      signal: stop.signal,
      onProgress: ({ sent }) => {
        if (sent === 1) {
          stop.abort();
        }
      },
    });

    expect(await texts(grace, general)).toHaveLength(1);
    expect(await texts(grace, random)).toHaveLength(0);
  });

  it("says where it failed", async () => {
    const { ada } = await messengersInServer();
    const failing = (route: string) =>
      runImport({
        client: api((server) => {
          server.answer(route, { status: 403, body: { code: "missing_permission", message: "no" } });
        }).client,
        messenger: ada,
        workspace,
        description: "",
        onProgress: () => undefined,
      }).catch((error: unknown) => error);

    expect(await failing("POST /api/v1/servers")).toEqual(new ImportFailure("server"));
    const channel = await failing(`POST /api/v1/servers/${serverId}/channels`);
    expect(channel).toEqual(new ImportFailure("channel", serverId));
    expect((channel as ImportFailure).serverId).toBe(serverId);
    expect(await failing(`GET /api/v1/servers/${serverId}`)).toEqual(new ImportFailure("channel", serverId));
  });
});
