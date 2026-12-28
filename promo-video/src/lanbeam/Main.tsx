import React from 'react';
import { AbsoluteFill, Audio, Sequence, interpolate, staticFile, useCurrentFrame } from 'remotion';
import { CaptionPill } from './components/CaptionPill';
import { FlashCut } from './components/FlashCut';
import { SlateTitleCard } from './components/SlateTitleCard';
import { useLanBeamFonts } from './fonts';
import { SceneBrandOpen } from './scenes/SceneBrandOpen';
import { SceneDeckDeal } from './scenes/SceneDeckDeal';
import { SceneFilterPreview } from './scenes/SceneFilterPreview';
import { SceneOutroLaunch } from './scenes/SceneOutroLaunch';
import { SceneSpotlightHero } from './scenes/SceneSpotlightHero';
import { SceneStreamEmbed } from './scenes/SceneStreamEmbed';
import { SceneTerminal3D } from './scenes/SceneTerminal3D';
import { SceneThemeIsolation } from './scenes/SceneThemeIsolation';
import { SFX, sfxDuration } from './sfx';
import { LB } from './theme';
import { CAPTIONS, FLASH_CUTS, LANBEAM_SHOTS, LANBEAM_TOTAL, TITLE_CARDS } from './timeline';

export type LanBeamPromoProps = {
  bgm?: boolean;
  bgmVolume?: number;
};

const BgmTrack: React.FC<{ baseVolume: number }> = ({ baseVolume }) => {
  const frame = useCurrentFrame();
  const fadeIn = interpolate(frame, [0, 24], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });
  const fadeOut = interpolate(frame, [LANBEAM_TOTAL - 45, LANBEAM_TOTAL], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });
  return <Audio src={staticFile('audio/bgm.mp3')} volume={baseVolume * fadeIn * fadeOut} />;
};

export const LanBeamMain: React.FC<LanBeamPromoProps> = ({
  bgm = true,
  bgmVolume = 0.22,
}) => {
  useLanBeamFonts();

  return (
    <AbsoluteFill style={{ backgroundColor: LB.obsidian2 }}>
      {/* Optional BGM track controlled by `bgm` inputProp (delivers both promo.mp4 & promo-nobgm.mp4 from single timeline!) */}
      {bgm ? (
        <Sequence from={0} durationInFrames={LANBEAM_TOTAL}>
          <BgmTrack baseVolume={bgmVolume} />
        </Sequence>
      ) : null}

      {/* Centralized beat- & action-pinned Freesound SFX cues */}
      {SFX.map((s) => (
        <Sequence key={s.id} from={s.from} durationInFrames={sfxDuration(s)}>
          <Audio src={staticFile(`audio/${s.src}`)} volume={s.volume} />
        </Sequence>
      ))}

      {/* 10 Shots */}
      <Sequence from={LANBEAM_SHOTS.open.from} durationInFrames={LANBEAM_SHOTS.open.duration}>
        <SceneBrandOpen duration={LANBEAM_SHOTS.open.duration} />
      </Sequence>

      <Sequence from={LANBEAM_SHOTS.hero.from} durationInFrames={LANBEAM_SHOTS.hero.duration}>
        <SceneSpotlightHero duration={LANBEAM_SHOTS.hero.duration} />
      </Sequence>

      <Sequence from={LANBEAM_SHOTS.card1.from} durationInFrames={LANBEAM_SHOTS.card1.duration}>
        <SlateTitleCard
          duration={LANBEAM_SHOTS.card1.duration}
          eyebrow={TITLE_CARDS.card1.eyebrow}
          text={TITLE_CARDS.card1.text}
          subDigits={TITLE_CARDS.card1.subDigits}
          sub={TITLE_CARDS.card1.sub}
          dark={TITLE_CARDS.card1.dark}
        />
      </Sequence>

      <Sequence from={LANBEAM_SHOTS.stream.from} durationInFrames={LANBEAM_SHOTS.stream.duration}>
        <SceneStreamEmbed duration={LANBEAM_SHOTS.stream.duration} />
      </Sequence>

      <Sequence from={LANBEAM_SHOTS.deal.from} durationInFrames={LANBEAM_SHOTS.deal.duration}>
        <SceneDeckDeal duration={LANBEAM_SHOTS.deal.duration} />
      </Sequence>

      <Sequence from={LANBEAM_SHOTS.filter.from} durationInFrames={LANBEAM_SHOTS.filter.duration}>
        <SceneFilterPreview duration={LANBEAM_SHOTS.filter.duration} />
      </Sequence>

      <Sequence from={LANBEAM_SHOTS.card2.from} durationInFrames={LANBEAM_SHOTS.card2.duration}>
        <SlateTitleCard
          duration={LANBEAM_SHOTS.card2.duration}
          eyebrow={TITLE_CARDS.card2.eyebrow}
          text={TITLE_CARDS.card2.text}
          subDigits={TITLE_CARDS.card2.subDigits}
          sub={TITLE_CARDS.card2.sub}
          dark={TITLE_CARDS.card2.dark}
        />
      </Sequence>

      <Sequence from={LANBEAM_SHOTS.theme.from} durationInFrames={LANBEAM_SHOTS.theme.duration}>
        <SceneThemeIsolation duration={LANBEAM_SHOTS.theme.duration} />
      </Sequence>

      <Sequence from={LANBEAM_SHOTS.cli.from} durationInFrames={LANBEAM_SHOTS.cli.duration}>
        <SceneTerminal3D duration={LANBEAM_SHOTS.cli.duration} />
      </Sequence>

      <Sequence from={LANBEAM_SHOTS.outro.from} durationInFrames={LANBEAM_SHOTS.outro.duration}>
        <SceneOutroLaunch duration={LANBEAM_SHOTS.outro.duration} />
      </Sequence>

      {/* Screen-space Q11-compliant 58px narration captions */}
      {CAPTIONS.map((c) => (
        <Sequence key={c.id} from={c.from} durationInFrames={c.duration}>
          <CaptionPill text={c.text} duration={c.duration} />
        </Sequence>
      ))}

      {/* Straddling Flash Cuts */}
      {FLASH_CUTS.map((cut) => (
        <Sequence key={cut} from={cut - 5} durationInFrames={10}>
          <FlashCut duration={10} />
        </Sequence>
      ))}
    </AbsoluteFill>
  );
};
