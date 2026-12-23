//! A single-authority model: check the fencing token and commit atomically.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Lease { token: u64, expires_at: u64 }
#[derive(Debug, PartialEq, Eq)]
pub enum Error { Busy, InvalidDuration, ClockOverflow, TokenExhausted, Stale, Complete, ClockRegression }

#[derive(Debug, Default)]
pub struct Job {
    generation: u64,
    lease: Option<Lease>,
    committed: Option<String>,
    last_now: u64,
}
impl Job {
    fn observe(&mut self, now: u64) -> Result<(), Error> {
        if now < self.last_now { return Err(Error::ClockRegression); }
        self.last_now = now;
        Ok(())
    }
    pub fn claim(&mut self, now: u64, ttl: u64) -> Result<Lease, Error> {
        self.observe(now)?;
        if self.committed.is_some() { return Err(Error::Complete); }
        if self.lease.is_some_and(|lease| now < lease.expires_at) { return Err(Error::Busy); }
        if ttl == 0 { return Err(Error::InvalidDuration); }
        let expires_at = now.checked_add(ttl).ok_or(Error::ClockOverflow)?;
        let token = self.generation.checked_add(1).ok_or(Error::TokenExhausted)?;
        let lease = Lease { token, expires_at };
        self.generation = token;
        self.lease = Some(lease);
        Ok(lease)
    }
    pub fn commit(&mut self, now: u64, lease: Lease, value: String) -> Result<(), Error> {
        self.observe(now)?;
        if self.committed.is_some() { return Err(Error::Complete); }
        if self.lease != Some(lease) || now >= lease.expires_at { return Err(Error::Stale); }
        self.committed = Some(value);
        self.lease = None;
        Ok(())
    }
    pub fn result(&self) -> Option<&str> { self.committed.as_deref() }
}
#[cfg(test)]
mod tests {
    use super::*;
    #[test] fn paused_worker_cannot_overwrite_replacement() {
        let mut job=Job::default();
        let a=job.claim(0,5).unwrap();
        let b=job.claim(5,5).unwrap();
        assert_eq!(job.commit(6,a,"old".into()),Err(Error::Stale));
        job.commit(7,b,"new".into()).unwrap();
        assert_eq!(job.commit(8,a,"old".into()),Err(Error::Complete));
        assert_eq!(job.result(),Some("new"));
    }
    #[test] fn no_overlapping_claim_and_expiry_is_exclusive() {
        let mut job=Job::default();
        let a=job.claim(0,5).unwrap();
        assert_eq!(job.claim(4,5),Err(Error::Busy));
        assert_eq!(job.commit(5,a,"old".into()),Err(Error::Stale));
        assert!(job.claim(5,5).is_ok());
    }
    #[test] fn complete_job_does_not_reopen() {
        let mut job=Job::default();
        let a=job.claim(0,2).unwrap();
        job.commit(1,a,"done".into()).unwrap();
        assert_eq!(job.claim(2,1),Err(Error::Complete));
    }
    #[test] fn rejects_zero_and_overflow_without_issuing_lease() {
        let mut job=Job::default();
        assert_eq!(job.claim(0,0),Err(Error::InvalidDuration));
        assert_eq!(job.claim(u64::MAX,1),Err(Error::ClockOverflow));
        assert_eq!(job.generation,0);
    }
    #[test] fn backwards_authority_clock_cannot_revive_lease() {
        let mut job=Job::default();
        let a=job.claim(0,5).unwrap();
        assert_eq!(job.commit(5,a,"old".into()),Err(Error::Stale));
        assert_eq!(job.commit(4,a,"old".into()),Err(Error::ClockRegression));
    }
    #[test] fn generation_never_wraps() {
        let mut job=Job { generation:u64::MAX, ..Job::default() };
        assert_eq!(job.claim(0,1),Err(Error::TokenExhausted));
    }
}
