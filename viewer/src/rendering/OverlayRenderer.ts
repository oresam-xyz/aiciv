import Phaser from 'phaser';
import { bus, Evt } from '../events/EventBus';
import { state } from '../state';
import { NIGHT_OVERLAY, WEATHER_OVERLAY } from '../Palette';

export class OverlayRenderer {
  private gfx: Phaser.GameObjects.Graphics;

  constructor(private scene: Phaser.Scene) {
    // scrollFactor(0) = screen-fixed. No redraw on camera move.
    this.gfx = scene.add.graphics().setDepth(100).setScrollFactor(0);

    bus.on(Evt.TimeChanged, this.onTimeChanged, this);
    bus.on(Evt.Snapshot, this.redraw, this);

    // Redraw on resize since dimensions change
    scene.scale.on('resize', this.redraw, this);
  }

  private onTimeChanged(_payload: { hourChanged: boolean; weatherChanged: boolean }) {
    this.redraw();
  }

  private redraw() {
    const g = this.gfx;
    g.clear();

    const hour = state.time.hour;
    const w = this.scene.scale.width;
    const h = this.scene.scale.height;

    // Night overlay
    let nightAlpha = 0;
    if (hour < 5 || hour > 21) {
      nightAlpha = NIGHT_OVERLAY.alphaMax;
    } else if (hour < 7) {
      nightAlpha = NIGHT_OVERLAY.alphaMax * (1 - (hour - 5) / 2);
    } else if (hour > 19) {
      nightAlpha = NIGHT_OVERLAY.alphaMax * ((hour - 19) / 2);
    }

    if (nightAlpha > 0.01) {
      g.fillStyle(NIGHT_OVERLAY.color, nightAlpha);
      g.fillRect(0, 0, w, h);
    }

    // Weather overlay
    const weatherFx = WEATHER_OVERLAY[state.time.weather];
    if (weatherFx && weatherFx.alpha > 0.01) {
      g.fillStyle(weatherFx.color, weatherFx.alpha);
      g.fillRect(0, 0, w, h);
    }
  }
}
