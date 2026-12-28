import React from 'react';
import { Composition } from 'remotion';
import { LanBeamMain } from './lanbeam/Main';
import { FPS, HEIGHT, LANBEAM_TOTAL, WIDTH } from './lanbeam/timeline';

export const Root: React.FC = () => {
  return (
    <Composition
      id="LanBeamPromo"
      component={LanBeamMain}
      defaultProps={{ bgm: true, bgmVolume: 0.22 }}
      durationInFrames={LANBEAM_TOTAL}
      fps={FPS}
      width={WIDTH}
      height={HEIGHT}
    />
  );
};
