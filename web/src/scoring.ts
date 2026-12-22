export type Outcomes = { sample: number; fulfilled: number; disputed: number; onTime: number }
export function riskTotal(total: number, s: Outcomes) {
  // Measured price premium is capped at 10%. It never changes the buyer's actual price.
  return Math.round(
    total *
      (1 +
        (0.04 * (s.sample - s.fulfilled) + 0.04 * s.disputed + 0.02 * (s.sample - s.onTime)) /
          (s.sample + 20)),
  )
}
