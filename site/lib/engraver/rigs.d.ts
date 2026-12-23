import type { Stage, View } from "./engine";
export type Genes = Record<string, number | string>;
export type Point = [number, number];
/** Points on the drawn animal that a label can point at; each rig returns the ones it has. */
export interface Anatomy { eye?: Point; eyes?: Point[]; head?: Point; fluke?: Point; tail?: Point; claw?: Point; limb?: (k: number, u?: number) => Point; ring?: (i: number) => Point }
export type Pose = Record<string, unknown>;
export type Rig = (genes: Genes) => (st: Stage, v: View, pose?: Pose) => Anatomy;
export const waptia: Rig, anomalocaris: Rig, opabinia: Rig, hallucigenia: Rig, wiwaxia: Rig, marrella: Rig, pikaia: Rig, aysheaia: Rig, bull: Rig, bear: Rig;
