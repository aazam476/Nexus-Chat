import { act, fireEvent, screen } from "@testing-library/react-native";
import { Text } from "react-native";

import { DesktopSourcePicker } from "../desktop/SourcePicker";
import type { CaptureChoice, CaptureSource, SourceChooser } from "../desktop/sourcePicker";
import { isolate } from "../i18n/bidi";
import { renderWithApp } from "../testing/renderWithApp";

const sources: CaptureSource[] = [
  { id: "screen:1:0", name: "Entire screen", kind: "screen", thumbnail: "data:image/png;base64,AA==" },
  { id: "window:7:0", name: "Quarterly report — Editor", kind: "window", thumbnail: "" },
];

/** Stands in for the app behind the picker. */
const appText = "The app";

const desktop = globalThis as { nexusDesktop?: { setSourceChooser?: jest.Mock } };

/** Renders the picker inside a fake desktop shell and returns the chooser it set. */
async function renderInShell(): Promise<{ choose: () => SourceChooser | undefined; set: jest.Mock }> {
  let chooser: SourceChooser | undefined;
  const set = jest.fn((next: SourceChooser | undefined) => {
    chooser = next;
  });
  desktop.nexusDesktop = { setSourceChooser: set };
  await renderWithApp(
    <DesktopSourcePicker>
      <Text>{appText}</Text>
    </DesktopSourcePicker>,
  );
  return { choose: () => chooser, set };
}

/** Asks the picker, as the shell does; the answer is wrapped so that awaiting this does not wait for it. */
async function ask(
  chooser: SourceChooser | undefined,
  audioAvailable = false,
): Promise<{ answer: Promise<CaptureChoice> }> {
  if (chooser === undefined) {
    throw new Error("the picker set no chooser");
  }
  let answer: Promise<CaptureChoice> = Promise.resolve(undefined);
  await act(() => {
    answer = chooser(sources, audioAvailable);
  });
  return { answer };
}

afterEach(() => {
  desktop.nexusDesktop = undefined;
});

describe("the desktop screen picker", () => {
  it("lists screens and windows and shares the one picked", async () => {
    const { choose } = await renderInShell();
    expect(screen.queryByText("Share your screen")).toBeNull();
    expect(screen.getByText(appText)).toBeVisible();
    const { answer } = await ask(choose());
    expect(screen.getByText("Share your screen")).toBeOnTheScreen();
    // Hidden while the picker is open, still mounted (a call goes on).
    expect(screen.queryByText(appText)).toBeNull();
    expect(screen.getByText(appText, { includeHiddenElements: true })).not.toBeVisible();
    expect(screen.getByText("Screens")).toBeOnTheScreen();
    expect(screen.getByText("Windows")).toBeOnTheScreen();
    expect(screen.queryByTestId("share-sound")).toBeNull();
    await fireEvent.press(screen.getByText(isolate("Quarterly report — Editor")));
    await expect(answer).resolves.toEqual({ id: "window:7:0", audio: false });
    expect(screen.queryByText("Share your screen")).toBeNull();
    expect(screen.getByText(appText)).toBeVisible();
  });

  it("shares the sound too when asked, where it can", async () => {
    const { choose } = await renderInShell();
    const { answer } = await ask(choose(), true);
    expect(screen.getByText("Its sound will not be shared.")).toBeOnTheScreen();
    await fireEvent.press(screen.getByTestId("share-sound"));
    expect(screen.getByText("Its sound will be shared.")).toBeOnTheScreen();
    expect(screen.getByRole("button", { name: "Don’t share its sound" })).toBeOnTheScreen();
    await fireEvent.press(screen.getByTestId("share-source-screen:1:0"));
    await expect(answer).resolves.toEqual({ id: "screen:1:0", audio: true });
  });

  it("shares nothing when cancelled, or when a newer request replaces it", async () => {
    const { choose } = await renderInShell();
    const { answer: first } = await ask(choose());
    const { answer: second } = await ask(choose());
    await expect(first).resolves.toBeUndefined();
    await fireEvent.press(screen.getByTestId("share-cancel"));
    await expect(second).resolves.toBeUndefined();
  });

  it("says when the OS offers nothing", async () => {
    const { choose } = await renderInShell();
    const chooser = choose();
    await act(() => {
      void chooser?.([], false);
    });
    expect(screen.getByText(/There is nothing to share/)).toBeOnTheScreen();
  });

  it("does nothing outside the desktop app, and lets go of the shell when it closes", async () => {
    await renderWithApp(
      <DesktopSourcePicker>
        <Text>{appText}</Text>
      </DesktopSourcePicker>,
    );
    expect(screen.queryByText("Share your screen")).toBeNull();
    const { set } = await renderInShell();
    await screen.unmount();
    expect(set).toHaveBeenLastCalledWith(undefined);
  });
});
