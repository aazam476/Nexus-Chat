/**
 * The screen and window picker of the desktop app. It takes the window's
 * place while the shell waits for an answer, with the app hidden but kept
 * running behind it (a call goes on), lists screens before windows with a
 * picture of each, and offers the sound too where the OS can capture it.
 */
import { Button, Heading, ListRow, Screen, Stack, Text, useTheme } from "@nexus-chat/ui";
import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Image, StyleSheet, View } from "react-native";

import { isolate } from "../i18n/bidi";
import { desktopCapture, type CaptureChoice, type CaptureSource } from "./sourcePicker";

/** Screens are listed before windows. */
const sourceKinds: readonly CaptureSource["kind"][] = ["screen", "window"];

interface Asked {
  sources: CaptureSource[];
  audioAvailable: boolean;
  answer: (choice: CaptureChoice) => void;
}

/** Answers the desktop shell's "which screen?" with the picker, in place of `children` while it is open. */
export function DesktopSourcePicker({ children }: { children: ReactNode }): ReactNode {
  const [asked, setAsked] = useState<Asked>();
  useEffect(() => {
    const bridge = desktopCapture();
    if (bridge === undefined) {
      return undefined;
    }
    bridge.setSourceChooser(
      (sources, audioAvailable) =>
        new Promise<CaptureChoice>((resolve) => {
          setAsked((earlier) => {
            earlier?.answer(undefined); // a newer request replaces one still open
            return { sources, audioAvailable, answer: resolve };
          });
        }),
    );
    return () => {
      bridge.setSourceChooser(undefined);
    };
  }, []);
  const done = (choice: CaptureChoice): void => {
    asked?.answer(choice);
    setAsked(undefined);
  };
  return (
    <>
      <View style={asked === undefined ? styles.shown : styles.hidden}>{children}</View>
      {asked === undefined ? null : (
        <SourcePicker sources={asked.sources} audioAvailable={asked.audioAvailable} onDone={done} />
      )}
    </>
  );
}

/** Props of {@link SourcePicker}. */
export interface SourcePickerProps {
  sources: CaptureSource[];
  audioAvailable: boolean;
  onDone: (choice: CaptureChoice) => void;
}

/** The screens and windows to choose from, and whether to share the sound. */
export function SourcePicker({ sources, audioAvailable, onDone }: SourcePickerProps): ReactNode {
  const { t } = useTranslation();
  const [audio, setAudio] = useState(false);
  const pick = (id: string) => () => {
    onDone({ id, audio: audioAvailable && audio });
  };
  return (
    <Screen>
      <Stack gap="md">
        <Heading>{t("sharePicker.title")}</Heading>
        <Text>{t("sharePicker.intro")}</Text>
        {audioAvailable ? (
          <SoundChoice
            audio={audio}
            toggle={() => {
              setAudio((current) => !current);
            }}
          />
        ) : null}
        {sources.length === 0 ? <Text tone="muted">{t("sharePicker.none")}</Text> : null}
        {sourceKinds.map((kind) => (
          <SourceGroup key={kind} kind={kind} sources={sources} pick={pick} />
        ))}
        <Button
          variant="secondary"
          label={t("sharePicker.cancel")}
          onPress={() => {
            onDone(undefined);
          }}
          testID="share-cancel"
        />
      </Stack>
    </Screen>
  );
}

/** Whether the shared screen's sound goes too, said in words and toggled with a button. */
function SoundChoice({ audio, toggle }: { audio: boolean; toggle: () => void }): ReactNode {
  const { t } = useTranslation();
  return (
    <Stack gap="xs">
      <Text live>{audio ? t("sharePicker.soundShared") : t("sharePicker.soundNotShared")}</Text>
      <Button
        variant="secondary"
        label={audio ? t("sharePicker.soundOff") : t("sharePicker.soundOn")}
        onPress={toggle}
        testID="share-sound"
      />
    </Stack>
  );
}

/** One kind of source, if there are any. */
function SourceGroup({
  kind,
  sources,
  pick,
}: {
  kind: CaptureSource["kind"];
  sources: CaptureSource[];
  pick: (id: string) => () => void;
}): ReactNode {
  const { t } = useTranslation();
  const ofKind = sources.filter((source) => source.kind === kind);
  if (ofKind.length === 0) {
    return null;
  }
  return (
    <Stack gap="xs">
      <Heading level={2}>{kind === "screen" ? t("sharePicker.screens") : t("sharePicker.windows")}</Heading>
      {ofKind.map((source) => (
        <ListRow
          key={source.id}
          title={isolate(source.name)}
          leading={<Thumbnail picture={source.thumbnail} />}
          onPress={pick(source.id)}
          testID={`share-source-${source.id}`}
        />
      ))}
    </Stack>
  );
}

/** A source's picture in a frame, or the empty frame when the OS gives none, so rows line up. */
function Thumbnail({ picture }: { picture: string }): ReactNode {
  const { colors } = useTheme();
  const frame = [styles.thumbnail, { borderColor: colors.border, backgroundColor: colors.surface }];
  return picture === "" ? (
    <View style={frame} />
  ) : (
    <Image source={{ uri: picture }} style={frame} accessible={false} alt="" />
  );
}

const styles = StyleSheet.create({
  shown: { flex: 1 },
  hidden: { display: "none" },
  thumbnail: { width: 80, height: 45, borderRadius: 4, borderWidth: 1 },
});
