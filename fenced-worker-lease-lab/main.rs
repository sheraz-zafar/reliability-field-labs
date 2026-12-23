use fenced_worker_lease_lab::Job;
fn main() {
    let mut job=Job::default();
    let stale=job.claim(0,5).unwrap();
    let active=job.claim(5,5).unwrap();
    println!("paused worker: {:?}",job.commit(6,stale,"stale".into()));
    job.commit(7,active,"replacement".into()).unwrap();
    println!("stored result: {:?}",job.result());
}
