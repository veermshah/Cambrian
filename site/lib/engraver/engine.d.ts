export const INK: string, PAPER: string, CORAL: string, GREEN: string, OCHRE: string, ROSE: string, SAGE: string;
export interface ViewOptions { x?: number; y?: number; s?: number; roll?: number; turn?: number; pitch?: number; flip?: number }
export class View {
  constructor(o?: ViewOptions);
  s: number;
}
export class Stage {
  constructor(w: number, h: number, wash?: CanvasImageSource | null);
  ink: CanvasRenderingContext2D;
  spacing: number;
  lw: number;
  boil: number;
  noTint?: boolean;
  begin(): void;
  end(ctx: CanvasRenderingContext2D, o?: { tint?: number; ink?: number }): void;
  measure(draw: () => void): [number, number, number, number];
  stroke(pts: number[][], width: number | ((u: number) => number), seed?: number, wobble?: number): void;
  shadow(draw: () => void, dx: number, dy: number, o?: { alpha?: number; soft?: number; period?: number }): void;
}
