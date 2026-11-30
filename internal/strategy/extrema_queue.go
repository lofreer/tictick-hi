package strategy

type pricePoint struct {
	index int
	price float64
}

// extremaQueue tracks one rolling extreme in amortized constant time.
type extremaQueue struct {
	points  []pricePoint
	head    int
	size    int
	maximum bool
}

func newExtremaQueue(window int, maximum bool) extremaQueue {
	return extremaQueue{points: make([]pricePoint, window), maximum: maximum}
}

func (queue *extremaQueue) front() pricePoint {
	return queue.points[queue.head]
}

func (queue *extremaQueue) push(index int, price float64) {
	capacity := len(queue.points)
	if queue.size > 0 && queue.front().index <= index-capacity {
		queue.head = (queue.head + 1) % capacity
		queue.size--
	}
	for queue.size > 0 {
		last := queue.points[(queue.head+queue.size-1)%capacity].price
		if queue.maximum && last > price || !queue.maximum && last < price {
			break
		}
		queue.size--
	}
	queue.points[(queue.head+queue.size)%capacity] = pricePoint{index: index, price: price}
	queue.size++
}
