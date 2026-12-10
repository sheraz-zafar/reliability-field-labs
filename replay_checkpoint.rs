//! Track the highest contiguous acknowledgement for one dense-offset stream.
use std::{collections::BTreeSet, num::NonZeroU64};

#[derive(Debug, PartialEq, Eq)]
pub enum Ack {
    Duplicate,
    Buffered,
    TooFarAhead,
    Advanced(u64),
}

#[derive(Debug)]
pub struct Checkpoint {
    contiguous: u64,
    window: NonZeroU64,
    pending: BTreeSet<u64>,
}

impl Checkpoint {
    /// Start at the last durable checkpoint. A first offset of 1 starts at 0.
    pub fn restore(last_contiguous: u64, window: NonZeroU64) -> Self {
        Self { contiguous: last_contiguous, window, pending: BTreeSet::new() }
    }

    /// The largest completed prefix; persistence is the caller's responsibility.
    pub fn contiguous(&self) -> u64 {
        self.contiguous
    }

    pub fn pending_count(&self) -> usize {
        self.pending.len()
    }

    /// Call only after the effect associated with the offset succeeds.
    pub fn ack(&mut self, offset: u64) -> Ack {
        if offset <= self.contiguous {
            return Ack::Duplicate;
        }
        if offset - self.contiguous > self.window.get() {
            return Ack::TooFarAhead;
        }
        if !self.pending.insert(offset) {
            return Ack::Duplicate;
        }

        let before = self.contiguous;
        while let Some(next) = self.contiguous.checked_add(1) {
            if !self.pending.remove(&next) {
                break;
            }
            self.contiguous = next;
        }
        if self.contiguous == before { Ack::Buffered } else { Ack::Advanced(self.contiguous) }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    fn at(offset: u64, window: u64) -> Checkpoint {
        Checkpoint::restore(offset, NonZeroU64::new(window).unwrap())
    }
    #[test]
    fn closes_gap_without_skipping_it() {
        let mut c = at(10, 8);
        assert_eq!(c.ack(13), Ack::Buffered);
        assert_eq!(c.ack(12), Ack::Buffered);
        assert_eq!(c.contiguous(), 10);
        assert_eq!(c.ack(11), Ack::Advanced(13));
        assert_eq!(c.pending_count(), 0);
    }
    #[test]
    fn duplicates_are_no_ops() {
        let mut c = at(0, 4);
        assert_eq!(c.ack(2), Ack::Buffered);
        assert_eq!(c.ack(2), Ack::Duplicate);
        assert_eq!(c.pending_count(), 1);
        assert_eq!(c.ack(1), Ack::Advanced(2));
        assert_eq!(c.ack(2), Ack::Duplicate);
    }
    #[test]
    fn bounded_window_admits_retry_after_progress() {
        let mut c = at(100, 3);
        for offset in 104..5000 {
            assert_eq!(c.ack(offset), Ack::TooFarAhead);
        }
        assert_eq!(c.ack(103), Ack::Buffered);
        assert_eq!(c.ack(102), Ack::Buffered);
        assert_eq!(c.pending_count(), 2);
        assert_eq!(c.ack(101), Ack::Advanced(103));
        assert_eq!(c.ack(104), Ack::Advanced(104));
    }
    #[test]
    fn restart_replays_unpersisted_successes() {
        let mut c = at(20, 8);
        assert_eq!(c.ack(21), Ack::Advanced(21));
        let persisted = c.contiguous();
        assert_eq!(c.ack(23), Ack::Buffered);
        assert_eq!(c.ack(22), Ack::Advanced(23));
        let mut recovered = at(persisted, 8);
        assert_eq!(recovered.pending_count(), 0);
        assert_eq!(recovered.ack(22), Ack::Advanced(22));
        assert_eq!(recovered.ack(23), Ack::Advanced(23));
    }
    #[test]
    fn maximum_offset_never_overflows() {
        let mut c = at(u64::MAX - 2, 2);
        assert_eq!(c.ack(u64::MAX), Ack::Buffered);
        assert_eq!(c.ack(u64::MAX - 1), Ack::Advanced(u64::MAX));
        assert_eq!(c.ack(u64::MAX), Ack::Duplicate);
    }
    #[test]
    fn every_four_offset_permutation_matches_prefix_oracle() {
        for a in 1_u64..=4 {
            for b in 1_u64..=4 {
                for d in 1_u64..=4 {
                    for e in 1_u64..=4 {
                        let order = [a, b, d, e];
                        if order.iter().copied().collect::<BTreeSet<_>>().len() != 4 {
                            continue;
                        }
                        let mut c = at(0, 4);
                        let mut seen = BTreeSet::new();
                        let mut before = 0;
                        for offset in order {
                            seen.insert(offset);
                            let expected = (1..=4).take_while(|i| seen.contains(i)).count() as u64;
                            let result = c.ack(offset);
                            assert_eq!(c.contiguous(), expected, "order={order:?}");
                            assert_eq!(result, if expected > before { Ack::Advanced(expected) } else { Ack::Buffered });
                            assert_eq!(c.pending_count(), seen.len() - expected as usize);
                            before = expected;
                        }
                    }
                }
            }
        }
    }
}
