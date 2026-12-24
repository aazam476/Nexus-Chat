import { fireEvent, screen, waitFor } from "@testing-library/react-native";

import { VoiceSection } from "../screens/admin/VoiceSection";
import { fakeServer } from "../testing/fakeServer";
import { ada, fakeConnection, renderWithApp } from "../testing/renderWithApp";

async function open(settings: object) {
  const server = fakeServer();
  server.answer("GET /api/v1/admin/voice", { status: 200, body: settings });
  server.answer("PUT /api/v1/admin/voice", { status: 204 });
  await renderWithApp(<VoiceSection />, fakeConnection(server, { user: { ...ada, isInstanceAdmin: true } }));
  return server.requests;
}

const puts = (requests: { method: string; body: unknown }[]) =>
  requests.filter((request) => request.method === "PUT").map((request) => request.body);

describe("the admin's call settings", () => {
  it("change the mode and the direct-call limit", async () => {
    const requests = await open({ mode: "auto", p2pCap: 6, turnHealthy: true });

    expect(await screen.findByText("Directly up to 6 people")).toBeOnTheScreen();
    expect(screen.queryByTestId("voice-turn-down")).toBeNull();
    await fireEvent.press(screen.getByTestId("voice-cap-more"));
    await fireEvent.press(screen.getByTestId("voice-cap-fewer"));
    await fireEvent.press(screen.getByTestId("voice-mode-1"));
    await waitFor(() => {
      expect(puts(requests)).toEqual([
        { mode: "auto", p2pCap: 7 },
        { mode: "auto", p2pCap: 5 },
        { mode: "sfu", p2pCap: 6 },
      ]);
    });
  });

  it("stop at the limits and warn when coturn is down", async () => {
    await open({ mode: "p2p", p2pCap: 8, turnHealthy: false });

    expect(await screen.findByText(/TURN server \(coturn\) isn't answering/)).toBeOnTheScreen();
    expect(screen.getByTestId("voice-cap-more")).toBeDisabled();
  });

  it("hide the limit when every call goes through the server", async () => {
    await open({ mode: "sfu", p2pCap: 2, turnHealthy: true });

    expect(await screen.findByText("✓ Always through the server")).toBeOnTheScreen();
    expect(screen.queryByTestId("voice-cap")).toBeNull();
  });
});
